import argparse
import os
import pathlib
import socket
import subprocess
import sys
import time

parser = argparse.ArgumentParser()
parser.add_argument("case")
parser.add_argument("--root", default=".")
args = parser.parse_args()
root = pathlib.Path(args.root)

if args.case == "success":
    print("fixture success")
    sys.exit(0)
if args.case == "missing-file":
    try:
        (root / "absent.txt").read_text()
    except Exception as exc:
        print(f"{type(exc).__name__}: {exc}", file=sys.stderr)
        sys.exit(2)
if args.case == "children":
    child = subprocess.run(
        [sys.executable, "-c", "import time; time.sleep(0.03); print('child-ok')"],
        capture_output=True,
        text=True,
    )
    print(child.stdout, end="")
    print("child_exit", child.returncode)
    sys.exit(child.returncode)
if args.case == "child-fails":
    child = subprocess.run([sys.executable, "-c", "import sys; sys.exit(7)"])
    print("child_exit", child.returncode)
    sys.exit(child.returncode)
if args.case == "permission":
    try:
        (root / "denied.txt").read_text()
    except Exception as exc:
        print(f"{type(exc).__name__}: {exc}", file=sys.stderr)
        sys.exit(13)
if args.case == "env-missing" and "NOOBUG_SYNTHETIC_REQUIRED" not in os.environ:
    print("required variable missing", file=sys.stderr)
    sys.exit(3)
if args.case == "loopback-refused":
    sock = socket.socket()
    sock.settimeout(0.2)
    try:
        sock.connect(("127.0.0.1", 1))
    except Exception as exc:
        print(f"{type(exc).__name__}: {exc}", file=sys.stderr)
        sys.exit(4)
if args.case == "timeout":
    time.sleep(2)
