package gatekit

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

const (
	fcgiVersion      = 1
	fcgiBeginRequest = 1
	fcgiEndRequest   = 3
	fcgiParams       = 4
	fcgiStdin        = 5
	fcgiStdout       = 6
	fcgiStderr       = 2
	fcgiRequestID    = 1
	fcgiMaxContent   = 32768
)

// writeFcgiRecord writes one or more FastCGI records for content, splitting
// content into chunks of at most 32768 bytes.
func writeFcgiRecord(w io.Writer, typ byte, reqID uint16, content []byte) error {
	if len(content) == 0 {
		return writeFcgiRecordChunk(w, typ, reqID, nil)
	}
	for len(content) > 0 {
		n := min(len(content), fcgiMaxContent)
		if err := writeFcgiRecordChunk(w, typ, reqID, content[:n]); err != nil {
			return err
		}
		content = content[n:]
	}
	return nil
}

func writeFcgiRecordChunk(w io.Writer, typ byte, reqID uint16, content []byte) error {
	var hdr [8]byte
	hdr[0] = fcgiVersion
	hdr[1] = typ
	binary.BigEndian.PutUint16(hdr[2:4], reqID)
	binary.BigEndian.PutUint16(hdr[4:6], uint16(len(content)))
	// paddingLen and reserved are zero.
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if len(content) > 0 {
		if _, err := w.Write(content); err != nil {
			return err
		}
	}
	return nil
}

func fcgiEncodeLen(n int) []byte {
	if n < 128 {
		return []byte{byte(n)}
	}
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(n)|(1<<31))
	return b
}

func fcgiEncodePair(buf *bytes.Buffer, name, value string) {
	buf.Write(fcgiEncodeLen(len(name)))
	buf.Write(fcgiEncodeLen(len(value)))
	buf.WriteString(name)
	buf.WriteString(value)
}

type fcgiParam struct {
	name, value string
}

// newFastCGIHTTPHandler returns a handler that proxies HTTP requests to a
// FastCGI responder listening on the Unix socket at sockPath.
func newFastCGIHTTPHandler(sockPath string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body []byte
		if r.Body != nil {
			var err error
			body, err = io.ReadAll(io.LimitReader(r.Body, 64<<20))
			if err != nil {
				http.Error(w, "fastcgi upstream error", http.StatusBadGateway)
				return
			}
		}

		var dialer net.Dialer
		dialer.Timeout = 10 * time.Second
		conn, err := dialer.DialContext(r.Context(), "unix", sockPath)
		if err != nil {
			http.Error(w, "fastcgi upstream error", http.StatusBadGateway)
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(90 * time.Second))

		// FCGI_BEGIN_REQUEST: role responder (1), flags 0 (non-keepalive).
		begin := []byte{0, 1, 0, 0, 0, 0, 0, 0}
		if err := writeFcgiRecord(conn, fcgiBeginRequest, fcgiRequestID, begin); err != nil {
			http.Error(w, "fastcgi upstream error", http.StatusBadGateway)
			return
		}

		host := r.Host
		serverName := host
		if h, _, err := net.SplitHostPort(host); err == nil {
			serverName = h
		}
		proto := r.Proto
		if proto == "" {
			proto = "HTTP/1.1"
		}
		params := []fcgiParam{
			{"REQUEST_METHOD", r.Method},
			{"QUERY_STRING", r.URL.RawQuery},
			{"REQUEST_URI", r.URL.RequestURI()},
			{"SCRIPT_NAME", r.URL.Path},
			{"SERVER_PROTOCOL", proto},
			{"REQUEST_SCHEME", "http"},
			{"REMOTE_ADDR", "127.0.0.1"},
			{"REMOTE_PORT", "0"},
			{"SERVER_NAME", serverName},
			{"HTTP_HOST", host},
			{"GATEWAY_INTERFACE", "CGI/1.1"},
		}
		if len(body) > 0 || r.ContentLength > 0 || r.Header.Get("Content-Type") != "" {
			params = append(params,
				fcgiParam{"CONTENT_TYPE", r.Header.Get("Content-Type")},
				fcgiParam{"CONTENT_LENGTH", strconv.FormatInt(int64(len(body)), 10)},
			)
		}
		// Forward headers as HTTP_<UPPER_NAME>, comma-joining multi-values.
		// Skip hop-by-hop headers plus Host/Content-Type/Content-Length,
		// which are represented by dedicated params above.
		headerNames := make([]string, 0, len(r.Header))
		for name := range r.Header {
			headerNames = append(headerNames, name)
		}
		// Deterministic order is not required by FastCGI, but keeps params stable.
		for i := 0; i < len(headerNames); i++ {
			for j := i + 1; j < len(headerNames); j++ {
				if strings.ToLower(headerNames[j]) < strings.ToLower(headerNames[i]) {
					headerNames[i], headerNames[j] = headerNames[j], headerNames[i]
				}
			}
		}
		for _, name := range headerNames {
			if isHopByHopHeader(name) {
				continue
			}
			key := "HTTP_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
			params = append(params, fcgiParam{key, strings.Join(r.Header[name], ",")})
		}

		var pbuf bytes.Buffer
		for _, p := range params {
			fcgiEncodePair(&pbuf, p.name, p.value)
		}
		if err := writeFcgiRecord(conn, fcgiParams, fcgiRequestID, pbuf.Bytes()); err != nil {
			http.Error(w, "fastcgi upstream error", http.StatusBadGateway)
			return
		}
		if err := writeFcgiRecord(conn, fcgiParams, fcgiRequestID, nil); err != nil {
			http.Error(w, "fastcgi upstream error", http.StatusBadGateway)
			return
		}
		if err := writeFcgiRecord(conn, fcgiStdin, fcgiRequestID, body); err != nil {
			http.Error(w, "fastcgi upstream error", http.StatusBadGateway)
			return
		}
		if err := writeFcgiRecord(conn, fcgiStdin, fcgiRequestID, nil); err != nil {
			http.Error(w, "fastcgi upstream error", http.StatusBadGateway)
			return
		}

		var outBuf, errBuf bytes.Buffer
		for {
			var hdr [8]byte
			if _, err := io.ReadFull(conn, hdr[:]); err != nil {
				if outBuf.Len() > 0 && err == io.EOF {
					break
				}
				http.Error(w, "fastcgi upstream error", http.StatusBadGateway)
				return
			}
			typ := hdr[1]
			contentLen := int(binary.BigEndian.Uint16(hdr[4:6]))
			paddingLen := int(hdr[6])
			content := make([]byte, contentLen+paddingLen)
			if _, err := io.ReadFull(conn, content); err != nil {
				http.Error(w, "fastcgi upstream error", http.StatusBadGateway)
				return
			}
			content = content[:contentLen]
			switch typ {
			case fcgiStdout:
				outBuf.Write(content)
			case fcgiStderr:
				errBuf.Write(content)
			case fcgiEndRequest:
				goto parsed
			}
		}
	parsed:

		if outBuf.Len() == 0 {
			http.Error(w, "fastcgi upstream error", http.StatusBadGateway)
			return
		}
		br := bufio.NewReader(bytes.NewReader(outBuf.Bytes()))
		mh, err := textproto.NewReader(br).ReadMIMEHeader()
		if err != nil {
			http.Error(w, "fastcgi upstream error", http.StatusBadGateway)
			return
		}
		respBody, err := io.ReadAll(br)
		if err != nil {
			http.Error(w, "fastcgi upstream error", http.StatusBadGateway)
			return
		}
		statusCode := http.StatusOK
		if st := mh.Get("Status"); st != "" {
			if fields := strings.Fields(st); len(fields) > 0 {
				if code, err := strconv.Atoi(fields[0]); err == nil && code > 0 {
					statusCode = code
				}
			}
		}
		mh.Del("Status")
		mh.Del("Transfer-Encoding")
		for k, vals := range mh {
			w.Header()[k] = append([]string(nil), vals...)
		}
		w.WriteHeader(statusCode)
		_, _ = w.Write(respBody)
	})
}

func isHopByHopHeader(name string) bool {
	switch strings.ToLower(name) {
	case "host", "connection", "keep-alive", "proxy-connection",
		"transfer-encoding", "te", "trailer", "upgrade",
		"content-type", "content-length":
		return true
	}
	return false
}
