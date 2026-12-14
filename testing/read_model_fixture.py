#!/usr/bin/env python3
"""Run the read model producer to generate fixture from item-slice kb."""

import os
import sys
import subprocess
from pathlib import Path

def main():
    if len(sys.argv) != 3 or sys.argv[1] != "--out":
        print("Usage: read_model_fixture.py --out <dir>")
        sys.exit(1)
        
    out_dir = Path(sys.argv[2])
    repo_root = Path(__file__).resolve().parents[1]
    
    # Set environment for the producer
    env = os.environ.copy()
    env['NOTTHOTT_HOME'] = str(out_dir.resolve())
    env['PYTHONPATH'] = str(repo_root)
    
    # Run the producer with --force from the repo root (where the data package lives)
    proc = subprocess.run(
        [
            sys.executable, 
            "-m", 
            "data.importer.scripts.wow_read_build",
            "--force"
        ],
        env=env,
        capture_output=True,
        text=True,
        cwd=repo_root
    )
    
    if proc.returncode != 0:
        print("Producer failed:")
        print("STDOUT:", proc.stdout)
        print("STDERR:", proc.stderr)
        sys.exit(proc.returncode)
    
    # Print the output
    print("STDOUT:", proc.stdout)
    print("STDERR:", proc.stderr)

if __name__ == "__main__":
    main()