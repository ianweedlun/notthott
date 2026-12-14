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
    
    # Copy db_paths.py to correct location for the producer
    src_db_paths = out_dir / "db_paths.py"
    dst_db_paths = out_dir / "wow-sync" / "databases" / "recipes" / "wow-forever-db" / "db_paths.py"
    dst_db_paths.parent.mkdir(parents=True, exist_ok=True)
    import shutil
    shutil.copy(src_db_paths, dst_db_paths)
    
    # Set environment for the producer
    env = os.environ.copy()
    env['NOTTHOTT_HOME'] = str(out_dir.resolve())
    
    # Add the current directory to Python path so it can find package structure
    env['PYTHONPATH'] = str(out_dir.resolve())
    
    # Run the producer with --force, from within the directory with the data module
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
        cwd=out_dir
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