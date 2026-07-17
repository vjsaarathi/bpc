package luabpc_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	luabpc "github.com/vjsaarathi/bpc/lua"
)

// writeSchema writes content to a temp .lua file and returns the path.
func writeSchema(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "schema-*.lua")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatalf("write schema: %v", err)
	}
	f.Close()
	return f.Name()
}

// ── Happy paths ──────────────────────────────────────────────────────────────

func TestEvalFile_MinimalFixedSchema(t *testing.T) {
	path := writeSchema(t, `
local bpc = require("bpc")
return bpc.layout("Simple")
    :field("version", 8)
    :field("flags",   8)
    :build()
`)
	cl, err := luabpc.EvalFile(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cl.Name != "Simple" {
		t.Errorf("name: want Simple, got %q", cl.Name)
	}
	fields := cl.Layout.Fields()
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(fields))
	}
	if fields[0].Name != "version" || fields[0].BitWidth() != 8 {
		t.Errorf("field[0]: want version/8, got %s/%d", fields[0].Name, fields[0].BitWidth())
	}
	if fields[1].Name != "flags" || fields[1].BitWidth() != 8 {
		t.Errorf("field[1]: want flags/8, got %s/%d", fields[1].Name, fields[1].BitWidth())
	}
	if cl.Layout.TotalBitLength() != 16 {
		t.Errorf("total bits: want 16, got %d", cl.Layout.TotalBitLength())
	}
}

func TestEvalFile_EnumField(t *testing.T) {
	path := writeSchema(t, `
local bpc = require("bpc")
local status = bpc.enum("Status")
    :variant(0, "OK",  "Success")
    :variant(1, "ERR", "Error")
    :build(8)
return bpc.layout("Frame")
    :field_enum("status", status)
    :build()
`)
	cl, err := luabpc.EvalFile(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	fields := cl.Layout.Fields()
	if len(fields) != 1 {
		t.Fatalf("expected 1 field, got %d", len(fields))
	}
	f := fields[0]
	if f.Name != "status" || f.BitWidth() != 8 {
		t.Errorf("field: want status/8, got %s/%d", f.Name, f.BitWidth())
	}
	// Enum values preserved via FieldMeta
	meta := cl.FieldMeta[0]
	if meta.EnumDef == nil {
		t.Fatal("EnumDef on FieldMeta is nil")
	}
	if meta.EnumDef.Name != "Status" {
		t.Errorf("enum name: want Status, got %q", meta.EnumDef.Name)
	}
	if len(meta.EnumDef.Variants) != 2 {
		t.Fatalf("expected 2 variants, got %d", len(meta.EnumDef.Variants))
	}
	v0 := meta.EnumDef.Variants[0]
	if v0.Key != 0 || v0.ShortName != "OK" || v0.Description != "Success" {
		t.Errorf("variant[0]: want 0/OK/Success, got %d/%s/%s", v0.Key, v0.ShortName, v0.Description)
	}
}

func TestEvalFile_VariableField_Bits(t *testing.T) {
	path := writeSchema(t, `
local bpc = require("bpc")
return bpc.layout("VarBits")
    :field("len", 8)
    :field_var("data", "len", bpc.BITS)
    :build()
`)
	cl, err := luabpc.EvalFile(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	fields := cl.Layout.Fields()
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(fields))
	}
	if fields[1].Width.Kind != 1 { // WidthVariable = 1
		t.Errorf("field data should be variable-width")
	}
	if fields[1].Width.SourceField != "len" {
		t.Errorf("source field: want len, got %q", fields[1].Width.SourceField)
	}
}

func TestEvalFile_VariableField_Bytes(t *testing.T) {
	path := writeSchema(t, `
local bpc = require("bpc")
return bpc.layout("VarBytes")
    :field("len", 8)
    :field_var("data", "len", bpc.BYTES)
    :build()
`)
	cl, err := luabpc.EvalFile(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Resolve against [0x03, 0xAA, 0xBB, 0xCC] to verify unit=Bytes
	resolved, err := cl.Layout.Resolve([]byte{0x03, 0xAA, 0xBB, 0xCC})
	if err != nil {
		t.Fatalf("resolve error: %v", err)
	}
	f, _ := resolved.GetFieldByName("data")
	if f.BitWidth() != 24 { // 3 bytes * 8
		t.Errorf("resolved width: want 24, got %d", f.BitWidth())
	}
}

func TestEvalFile_NestedLayout(t *testing.T) {
	path := writeSchema(t, `
local bpc = require("bpc")
local hdr = bpc.layout("Header")
    :field("id",  16)
    :field("len", 16)
    :build()
return bpc.layout("Packet")
    :field_layout("header", hdr)
    :field("checksum", 16)
    :build()
`)
	cl, err := luabpc.EvalFile(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	fields := cl.Layout.Fields()
	if len(fields) != 2 {
		t.Fatalf("expected 2 fields (header, checksum), got %d", len(fields))
	}
	// header should occupy 32 bits (16+16)
	if fields[0].BitWidth() != 32 {
		t.Errorf("header width: want 32, got %d", fields[0].BitWidth())
	}
	// NestedMeta pointer set
	meta := cl.FieldMeta[0]
	if meta.NestedMeta == nil {
		t.Fatal("NestedMeta is nil for field_layout field")
	}
	if meta.NestedMeta.Name != "Header" {
		t.Errorf("nested name: want Header, got %q", meta.NestedMeta.Name)
	}
}

func TestEvalFile_EnumValueMap(t *testing.T) {
	path := writeSchema(t, `
local bpc = require("bpc")
local e = bpc.enum("Kind")
    :variant(1, "A",     "IPv4")
    :variant(2, "NS",    "Name Server")
    :variant(5, "CNAME", "Canonical Name")
    :build(16)
return bpc.layout("R")
    :field_enum("type", e)
    :build()
`)
	cl, err := luabpc.EvalFile(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Verify ValueMap on the EnumDef
	def := cl.FieldMeta[0].EnumDef
	vm := def.ValueMap()
	if vm[1] != "A" || vm[2] != "NS" || vm[5] != "CNAME" {
		t.Errorf("ValueMap unexpected: %v", vm)
	}
	// Verify description preserved in Variants
	if def.Variants[2].Description != "Canonical Name" {
		t.Errorf("description: want Canonical Name, got %q", def.Variants[2].Description)
	}
}

func TestEvalFile_DynamicFields(t *testing.T) {
	// Lua control flow to build fields programmatically.
	path := writeSchema(t, `
local bpc = require("bpc")
local b = bpc.layout("Dynamic")
for i = 1, 4 do
    b:field("ch" .. i, 8)
end
return b:build()
`)
	cl, err := luabpc.EvalFile(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cl.Layout.Fields()) != 4 {
		t.Errorf("expected 4 fields, got %d", len(cl.Layout.Fields()))
	}
	if cl.Layout.TotalBitLength() != 32 {
		t.Errorf("total bits: want 32, got %d", cl.Layout.TotalBitLength())
	}
}

func TestEvalFile_FullDNSSchema(t *testing.T) {
	// The exact schema from the user's approved API example.
	path := filepath.Join("..", "examples", "dns.lua")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		t.Skip("examples/dns.lua not found; skipping integration test")
	}
	cl, err := luabpc.EvalFile(path)
	if err != nil {
		t.Fatalf("DNS schema error: %v", err)
	}
	if cl.Name != "DnsPacket" {
		t.Errorf("name: want DnsPacket, got %q", cl.Name)
	}
}

func TestEvalFile_EthernetIPv4TCPSchema(t *testing.T) {
	path := filepath.Join("..", "examples", "ethernet_ipv4_tcp.lua")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		t.Skip("examples/ethernet_ipv4_tcp.lua not found; skipping integration test")
	}
	cl, err := luabpc.EvalFile(path)
	if err != nil {
		t.Fatalf("Ethernet/IPv4/TCP schema error: %v", err)
	}
	if cl.Name != "EthernetIPv4TCP" {
		t.Errorf("name: want EthernetIPv4TCP, got %q", cl.Name)
	}
	// Should have 3 top-level nested fields: ethernet, ipv4, tcp.
	fields := cl.Layout.Fields()
	if len(fields) != 3 {
		t.Errorf("expected 3 top-level fields (ethernet, ipv4, tcp), got %d", len(fields))
	}
	// Total bits: ethernet(112) + ipv4(160) + tcp(160) = 432.
	if cl.Layout.TotalBitLength() != 432 {
		t.Errorf("expected 432 total bits, got %d", cl.Layout.TotalBitLength())
	}
}


func TestEvalFile_SyntaxError(t *testing.T) {
	path := writeSchema(t, `local bpc = require("bpc" -- missing paren`)
	_, err := luabpc.EvalFile(path)
	if err == nil {
		t.Fatal("expected error for syntax error, got nil")
	}
}

func TestEvalFile_WrongReturnType(t *testing.T) {
	path := writeSchema(t, `return "not a layout"`)
	_, err := luabpc.EvalFile(path)
	if err == nil {
		t.Fatal("expected error for wrong return type")
	}
}

func TestEvalFile_ReturnEnumNotLayout(t *testing.T) {
	path := writeSchema(t, `
local bpc = require("bpc")
return bpc.enum("Bad"):variant(1, "X", "desc"):build(8)
`)
	_, err := luabpc.EvalFile(path)
	if err == nil {
		t.Fatal("expected error when returning EnumDef instead of CompiledLayout")
	}
}

func TestEvalFile_DuplicateFieldName(t *testing.T) {
	path := writeSchema(t, `
local bpc = require("bpc")
return bpc.layout("Bad")
    :field("x", 8)
    :field("x", 8)
    :build()
`)
	_, err := luabpc.EvalFile(path)
	if err == nil {
		t.Fatal("expected error for duplicate field name")
	}
}

func TestEvalFile_ForwardReference(t *testing.T) {
	path := writeSchema(t, `
local bpc = require("bpc")
return bpc.layout("Bad")
    :field_var("data", "len", bpc.BYTES)
    :field("len", 8)
    :build()
`)
	_, err := luabpc.EvalFile(path)
	if err == nil {
		t.Fatal("expected error for forward reference")
	}
}

func TestEvalFile_InvalidUnitConstant(t *testing.T) {
	path := writeSchema(t, `
local bpc = require("bpc")
return bpc.layout("Bad")
    :field("len", 8)
    :field_var("data", "len", 99)
    :build()
`)
	_, err := luabpc.EvalFile(path)
	if err == nil {
		t.Fatal("expected error for invalid unit constant")
	}
}

func TestEvalFile_EnumZeroBits(t *testing.T) {
	path := writeSchema(t, `
local bpc = require("bpc")
local e = bpc.enum("Bad"):variant(1, "X", "desc"):build(0)
return bpc.layout("L"):field_enum("f", e):build()
`)
	_, err := luabpc.EvalFile(path)
	if err == nil {
		t.Fatal("expected error for zero-bit enum")
	}
}

func TestEvalFile_FieldEnumWrongType(t *testing.T) {
	// Passing a LayoutBuilder where an EnumDef is expected.
	path := writeSchema(t, `
local bpc = require("bpc")
local notEnum = bpc.layout("X"):field("a", 8):build()
return bpc.layout("Bad"):field_enum("f", notEnum):build()
`)
	_, err := luabpc.EvalFile(path)
	if err == nil {
		t.Fatal("expected error when passing CompiledLayout where EnumDef expected")
	}
}
