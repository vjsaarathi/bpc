# Binary Protocol Composer (BPC)

`bpc` (Binary Protocol Composer) lets you define binary protocol schemas in Lua and visually inspect, navigate, and edit binary data files that conform to the schema.

## Features

- **Schema Definition in Lua:** Define complex binary layouts using a flexible and scriptable Lua API.
- **Bit-level Parsing:** Read and parse binary data down to the bit level.
- **Interactive TUI:** Explore binary data visually using a terminal UI built with BubbleTea.
- **Packet Diagrams:** View schemas mapped cleanly to a configurable bit-width packet diagram.

## Installation

```sh
go install github.com/vjsaarathi/bpc/cmd/bpc@latest
```

## Usage

You can run `bpc` directly to launch the interactive file picker, or pass the schema and data explicitly:

```sh
bpc --schema examples/dns.lua --data my_dns_packet.bin
```

### Flags

- `-s, --schema`: Path to the Lua schema file (`.lua`).
- `-d, --data`: Path to the binary data file.
- `-w, --row-width`: Bits per row in the packet diagram (default: 32).

## Examples

Check out the [`examples/`](examples/) directory for sample Lua schemas (e.g., DNS, Ethernet/IPv4/TCP).
