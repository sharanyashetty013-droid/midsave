#!/usr/bin/env python3
"""Fail if a record is incomplete or its number is out of sequence."""

from pathlib import Path


def main():
    try:
        with Path("data.txt").open("rb") as data:
            count = 0
            for count, line in enumerate(data, start=1):
                expected = f"{count}\n".encode("ascii")
                if line != expected:
                    print(f"BROKEN at line {count}: expected {expected!r}, found {line!r}")
                    return 1
    except OSError as error:
        print(f"BROKEN: {error}")
        return 1

    if count == 0:
        print("BROKEN: no records")
        return 1

    print(f"OK, {count} lines")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
