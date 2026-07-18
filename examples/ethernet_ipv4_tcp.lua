-- ethernet_ipv4_tcp.lua — Ethernet/IPv4/TCP frame schema for bpc
-- Tests mixed bit widths: 4, 6, 2, 3, 8, 9, 13, 16, 32, 48 bits.
-- Great for stressing the row-wrapping and bit-ruler in the TUI.

local bpc = require("bpc")

-- ── Enums ────────────────────────────────────────────────────────────────────

local ethertype_enum = bpc.enum("EtherType")
    :variant(0x0800, "IPv4", "Internet Protocol v4")
    :variant(0x0806, "ARP",  "Address Resolution Protocol")
    :variant(0x86DD, "IPv6", "Internet Protocol v6")
    :variant(0x8100, "VLAN", "802.1Q VLAN Tag")
    :build(16)

local ip_proto_enum = bpc.enum("IPProtocol")
    :variant(1,  "ICMP", "Internet Control Message Protocol")
    :variant(6,  "TCP",  "Transmission Control Protocol")
    :variant(17, "UDP",  "User Datagram Protocol")
    :variant(89, "OSPF", "Open Shortest Path First")
    :build(8)

-- ── Ethernet Header (112 bits = 48 + 48 + 16) ────────────────────────────────

local ethernet_layout = bpc.layout("Ethernet")
    :field("dst_mac",  48)   -- destination MAC address
    :field("src_mac",  48)   -- source MAC address
    :field_enum("ethertype", ethertype_enum)  -- 16-bit EtherType
    :build()

-- ── IPv4 Header (160 bits fixed) ─────────────────────────────────────────────
--
-- Bit layout per row (32 bits):
--   Row 0:  version(4) | ihl(4) | dscp(6) | ecn(2) | total_length(16)
--   Row 1:  identification(16) | flags(3) | frag_offset(13)
--   Row 2:  ttl(8) | protocol(8) | hdr_checksum(16)
--   Row 3:  src_ip(32)
--   Row 4:  dst_ip(32)

local ipv4_layout = bpc.layout("IPv4")
    :field("version",         4)   -- IP version (4 = IPv4)
    :field("ihl",             4)   -- Internet Header Length (in 32-bit words)
    :field("dscp",            6)   -- Differentiated Services Code Point
    :field("ecn",             2)   -- Explicit Congestion Notification
    :field("total_length",   16)   -- Total packet length in bytes
    :field("identification", 16)   -- Fragment identification
    :field("flags",           3)   -- Fragmentation flags
    :field("frag_offset",    13)   -- Fragment offset (in 8-byte units)
    :field("ttl",             8)   -- Time To Live
    :field_enum("protocol", ip_proto_enum)  -- Transport protocol
    :field("hdr_checksum",   16)   -- Header checksum
    :field("src_ip",         32)   -- Source IPv4 address
    :field("dst_ip",         32)   -- Destination IPv4 address
    :build()

-- ── TCP Header (160 bits fixed) ──────────────────────────────────────────────
--
-- Bit layout per row (32 bits):
--   Row 0:  src_port(16) | dst_port(16)
--   Row 1:  seq_num(32)
--   Row 2:  ack_num(32)
--   Row 3:  data_offset(4) | reserved(3) | tcp_flags(9) | window_size(16)
--   Row 4:  checksum(16) | urgent_ptr(16)

local tcp_layout = bpc.layout("TCP")
    :field("src_port",    16)   -- Source port
    :field("dst_port",    16)   -- Destination port
    :field("seq_num",     32)   -- Sequence number
    :field("ack_num",     32)   -- Acknowledgement number
    :field("data_offset",  4)   -- Data offset (header length in 32-bit words)
    :field("reserved",     3)   -- Reserved (must be 0)
    :field("tcp_flags",    9)   -- Control flags (SYN, ACK, FIN, RST, PSH, URG…)
    :field("window_size", 16)   -- Receive window size
    :field("checksum",    16)   -- Checksum
    :field("urgent_ptr",  16)   -- Urgent pointer
    :build()

-- ── Root layout ──────────────────────────────────────────────────────────────

return bpc.layout("EthernetIPv4TCP")
    :field_layout("ethernet", ethernet_layout)
    :field_layout("ipv4",     ipv4_layout)
    :field_layout("tcp",      tcp_layout)
    :build()
