#!/usr/bin/env python3
"""Write numbered records to data.txt, with an optional torn-write demonstration."""

import os
import time
from pathlib import Path


def main():
    torn_write = os.environ.get("MIDSAVE_TORN_WRITE") == "1"
    with Path("data.txt").open("ab", buffering=0) as output:
        for number in range(1, 1001):
            record = f"{number}\n".encode("ascii")
            if torn_write:
                output.write(record[:-1])
                time.sleep(0.15)
                output.write(b"\n")
            else:
                output.write(record)
                time.sleep(0.05)


if __name__ == "__main__":
    main()
