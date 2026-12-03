#!/usr/bin/env python3
"""Package the pinned TinyGo ESP32-S3 RAM image and appended XIP for flash at 0x0."""

import argparse
import hashlib
import struct
from pathlib import Path

SECTOR = 4096
SETTINGS_START, SETTINGS_END = 0x1FE000, 0x200000
FLASH_4_MIB = 2  # Espressif image-header size code.
XIP = (("_irom_flash_addr", ".text"), ("_drom_flash_addr", ".rodata"))


def require(condition, message):
    if not condition:
        raise ValueError(message)


def elf_info(elf):
    require(len(elf) >= 52 and elf[:7] == b"\x7fELF\x01\x01\x01", "expected ELF32 LE")
    header = struct.unpack_from("<16sHHIIIIIHHHHHH", elf)
    require(header[1:4] == (2, 94, 1), "expected Xtensa executable ELF")
    start, size, count, names = header[6], *header[11:14]
    require(size == 40 and 0 < names < count and start + size * count <= len(elf), "bad ELF sections")
    rows = [struct.unpack_from("<10I", elf, start + size * i) for i in range(count)]

    def data(section):
        offset, length = section[4:6]
        require(section[1] != 8 and offset + length <= len(elf), "bad ELF section data")
        return elf[offset:offset + length]

    def name(strings, offset):
        finish = strings.find(b"\0", offset)
        require(finish >= offset, "bad ELF string")
        return strings[offset:finish].decode("ascii")

    strings = data(rows[names])
    sections = {name(strings, row[0]): row for row in rows}
    symtab = sections[".symtab"]
    require(symtab[1] == 2 and symtab[6] < count and symtab[9] == 16, "bad ELF symbol table")
    strings = data(rows[symtab[6]])
    required = {symbol for symbol, _ in XIP} | {"_settings_start", "_settings_end"}
    symbols = {}
    for offset, value, *_ in struct.iter_unpack("<IIIBBH", data(symtab)):
        symbol = name(strings, offset)
        if symbol in required:
            require(symbol not in symbols, "duplicate image symbol")
            symbols[symbol] = value
    require(symbols.keys() == required, "missing image symbols")
    return header[4], sections, symbols, data


def package(raw, elf):
    entry, sections, symbols, section_data = elf_info(elf)
    require((symbols["_settings_start"], symbols["_settings_end"]) == (SETTINGS_START, SETTINGS_END),
            "unexpected settings reservation")
    require((len(raw) + SECTOR - 1) // SECTOR * SECTOR <= SETTINGS_START, "image overlaps settings")
    require(len(raw) >= 24 and raw[:2] == b"\xe9\x02" and raw[12:14] == b"\x09\x00" and raw[23] == 1,
            "expected ESP32-S3 two-segment RAM image with digest")
    require(struct.unpack_from("<I", raw, 4)[0] == entry, "ROM/ELF entry mismatch")
    offset, checksum, bases = 24, 0xEF, {}
    ram_sections = {sections[key][3]: sections[key] for key in (".data", ".iram")}
    for _ in range(2):
        require(offset + 8 <= len(raw), "truncated RAM header")
        address, size = struct.unpack_from("<II", raw, offset)
        offset += 8
        section = ram_sections.pop(address, None)
        require(section is not None and address % 4 == 0 and 0 < size <= 0x100000 and size % 4 == 0
                and offset + size <= len(raw), "bad RAM segment")
        actual = raw[offset:offset + size]
        expected = bytearray(section_data(section))
        expected.extend(bytes((-len(expected)) % 4))
        require(len(expected) == size, "RAM section size mismatch")
        for symbol, _ in XIP:
            relative = symbols[symbol] - address
            if 0 <= relative <= size - 4:
                require(symbol not in bases and relative % 4 == 0, "bad XIP pointer in RAM")
                bases[symbol] = struct.unpack_from("<I", actual, relative)[0]
                expected[relative:relative + 4] = actual[relative:relative + 4]
        require(actual == expected, "RAM bytes differ from ELF")
        for byte in actual:
            checksum ^= byte
        offset += size
    digest_offset = (offset + 16) & ~15
    appended = digest_offset + 32
    require(checksum == raw[digest_offset - 1] and appended <= len(raw)
            and not any(raw[offset:digest_offset - 1]), "bad ROM checksum or padding")
    require(hashlib.sha256(raw[:digest_offset]).digest() == raw[digest_offset:appended], "bad ROM digest")

    previous_end = appended
    for symbol, section in XIP:
        row = sections[section]
        data = section_data(row)
        base = bases.get(symbol, 0)
        start = base + (row[3] & 0xFFFF)
        end = start + len(data)
        require(base and base % 0x10000 == 0 and previous_end <= start and end <= len(raw)
                and data and raw[start:end] == data, "appended XIP differs from ELF")
        previous_end = end
    require(previous_end == len(raw), "unexpected bytes after appended XIP")

    formatted = bytearray(raw)
    formatted[3] = (formatted[3] & 0x0F) | (FLASH_4_MIB << 4)
    formatted[digest_offset:appended] = hashlib.sha256(formatted[:digest_offset]).digest()
    return formatted


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--raw", type=Path, required=True)
    parser.add_argument("--elf", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    args = parser.parse_args()
    try:
        formatted = package(args.raw.read_bytes(), args.elf.read_bytes())
        with args.output.open("xb") as output:
            output.write(formatted)
    except (OSError, ValueError, KeyError, IndexError, struct.error) as error:
        parser.exit(1, f"ESP32-S3 image rejected: {error}\n")
    print(f"Validated ESP32-S3 image: {len(formatted)} bytes, SHA-256 {hashlib.sha256(formatted).hexdigest()}")


if __name__ == "__main__":
    main()
