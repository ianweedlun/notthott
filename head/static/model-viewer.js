import * as THREE from 'three';
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js';

const section = document.querySelector('.model-section[data-model-url]');
if (section) {
  const canvas = section.querySelector('canvas');
  const status = section.querySelector('.model-status');
  const statusText = section.querySelector('.model-status-text');
  const retryBtn = section.querySelector('.model-retry');
  const url = section.getAttribute('data-model-url');
  const manifestStatus = section.getAttribute('data-model-status') || 'exported';

  // Render-on-demand in both modes: no idle animation loop and never any
  // auto-rotation on load. prefers-reduced-motion additionally gets a single
  // static first frame at the fixed azimuth, and only an explicit user gesture
  // (drag, key, or button) re-renders.
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  section.dataset.motion = reduced ? 'reduced' : 'full';

  let cancelled = false;
  let controlsBound = false;
  if (retryBtn) {
    retryBtn.addEventListener('click', () => {
      load();
    });
  }
  window.addEventListener('pagehide', () => {
    cancelled = true;
  });

  let renderer = null;
  let scene = null;
  let camera = null;
  let azimuth = 0.6;
  let polar = 1.15;
  let distance = 4;
  let fitDistance = 4;
  let target = null;

  function placeCamera() {
    if (!camera || !target) return;
    const sp = Math.sin(polar);
    const cp = Math.cos(polar);
    camera.position.set(
      target.x + distance * sp * Math.sin(azimuth),
      target.y + distance * cp,
      target.z + distance * sp * Math.cos(azimuth)
    );
    camera.lookAt(target);
  }

  function render() {
    if (renderer && scene && camera) {
      placeCamera();
      renderer.render(scene, camera);
    }
  }

  function resetView() {
    azimuth = 0.6;
    polar = 1.15;
    distance = fitDistance;
    render();
  }

  function bindControls() {
    function act(name) {
      if (name === 'left') azimuth -= 0.25;
      else if (name === 'right') azimuth += 0.25;
      else if (name === 'up') polar = Math.max(0.15, polar - 0.15);
      else if (name === 'down') polar = Math.min(Math.PI - 0.15, polar + 0.15);
      else if (name === 'in') distance = Math.max(0.5, distance * 0.85);
      else if (name === 'out') distance = Math.min(40, distance * 1.18);
      else if (name === 'reset') {
        resetView();
        return;
      }
      render();
    }

    section.querySelectorAll('[data-model-action]').forEach((b) => {
      b.addEventListener('click', () => {
        act(b.getAttribute('data-model-action'));
      });
    });

    canvas.addEventListener('keydown', (e) => {
      const map = {
        ArrowLeft: 'left',
        ArrowRight: 'right',
        ArrowUp: 'up',
        ArrowDown: 'down',
        '+': 'in',
        '=': 'in',
        '-': 'out',
        '_': 'out',
        r: 'reset',
        R: 'reset',
      };
      if (map[e.key]) {
        e.preventDefault();
        act(map[e.key]);
      } else if (e.key === 'Escape') {
        canvas.blur();
      }
    });

    let dragging = false;
    let lx = 0;
    let ly = 0;
    canvas.addEventListener('pointerdown', (e) => {
      dragging = true;
      lx = e.clientX;
      ly = e.clientY;
      canvas.setPointerCapture(e.pointerId);
    });
    canvas.addEventListener('pointermove', (e) => {
      if (!dragging) return;
      azimuth += (e.clientX - lx) * 0.01;
      polar = Math.min(Math.PI - 0.15, Math.max(0.15, polar - (e.clientY - ly) * 0.01));
      lx = e.clientX;
      ly = e.clientY;
      render();
    });
    canvas.addEventListener('pointerup', () => {
      dragging = false;
    });
  }

  function setStatus(text) {
    if (status) status.hidden = false;
    if (statusText) statusText.textContent = text;
    else if (status) status.textContent = text;
  }

  function load() {
    if (cancelled || !canvas || !url) return;
    const wrap = canvas.parentElement;
    if (wrap) wrap.dataset.state = 'loading';
    if (retryBtn) retryBtn.hidden = true;
    setStatus('Loading model\u2026 0 bytes received');

    try {
      renderer = new THREE.WebGLRenderer({ canvas, antialias: true });
    } catch (_e) {
      if (wrap) wrap.dataset.state = 'error';
      setStatus(
        '3D rendering is unavailable in this browser (manifest status ' +
          manifestStatus +
          '). The table below lists the recorded export facts.'
      );
      if (retryBtn) retryBtn.hidden = false;
      return;
    }

    const w = (wrap && wrap.clientWidth) || 640;
    const h = (wrap && wrap.clientHeight) || 400;
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
    renderer.setSize(w, h, false);
    scene = new THREE.Scene();
    scene.background = new THREE.Color('#14161a');
    camera = new THREE.PerspectiveCamera(45, w / h, 0.05, 500);
    scene.add(new THREE.HemisphereLight(0xffffff, 0x334155, 1.1));
    const key = new THREE.DirectionalLight(0xffffff, 1.6);
    key.position.set(2, 4, 3);
    scene.add(key);
    const fill = new THREE.DirectionalLight(0xffffff, 0.5);
    fill.position.set(-3, 1, -2);
    scene.add(fill);

    new GLTFLoader().load(
      url,
      (gltf) => {
        if (cancelled) return;
        const model = gltf.scene;
        const box = new THREE.Box3().setFromObject(model);
        target = box.getCenter(new THREE.Vector3());
        const size = box.getSize(new THREE.Vector3());
        const maxDim = Math.max(size.x, size.y, size.z, 0.001);
        fitDistance = Math.max(1.2, maxDim * 2.2);
        distance = fitDistance;
        scene.add(model);
        if (wrap) wrap.dataset.state = 'ready';
        if (status) status.hidden = true;
        render();
      },
      (event) => {
        if (cancelled || !event || !event.lengthComputable) return;
        setStatus(
          'Loading model\u2026 ' +
            event.loaded.toLocaleString() +
            ' of ' +
            event.total.toLocaleString() +
            ' bytes received'
        );
      },
      () => {
        if (cancelled) return;
        if (wrap) wrap.dataset.state = 'error';
        setStatus(
          'Model failed to load (manifest status ' +
            manifestStatus +
            '). The table below lists the recorded export facts. Retry re-fetches the same immutable URL.'
        );
        if (retryBtn) retryBtn.hidden = false;
      }
    );

    if (!controlsBound) {
      controlsBound = true;
      bindControls();
    }
  }

  if ('IntersectionObserver' in window) {
    // No early-margin option: zero model requests until the section actually
    // intersects the viewport.
    const io = new IntersectionObserver((entries) => {
      entries.forEach((en) => {
        if (en.isIntersecting) {
          io.disconnect();
          load();
        }
      });
    });
    io.observe(section);
  } else {
    load();
  }
}
