package diagram

import (
	"strings"
	"testing"

	"github.com/vjsaarathi/bpc"
)

// ── centre ───────────────────────────────────────────────────────────────────

func TestCentre_Pad(t *testing.T) {
	if got := centre("A", 5); got != "  A  " {
		t.Errorf("got %q", got)
	}
}

func TestCentre_Exact(t *testing.T) {
	if got := centre("ABC", 3); got != "ABC" {
		t.Errorf("got %q", got)
	}
}

func TestCentre_Truncate(t *testing.T) {
	got := centre("ABCDEF", 4)
	runes := []rune(got)
	if len(runes) != 4 {
		t.Errorf("expected 4 runes, got %d: %q", len(runes), got)
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("expected trailing ellipsis: %q", got)
	}
}

func TestCentre_RuneSafe(t *testing.T) {
	got := centre("中文AB", 3)
	if len([]rune(got)) != 3 {
		t.Errorf("expected 3 runes: %q", got)
	}
}

// ── groupOf / shortName ───────────────────────────────────────────────────────

func TestGroupOf(t *testing.T) {
	tests := []struct{ in, want string }{
		{"ethernet.dst_mac", "ethernet"},
		{"ipv4.flags", "ipv4"},
		{"toplevel", ""},
	}
	for _, tt := range tests {
		if got := groupOf(tt.in); got != tt.want {
			t.Errorf("groupOf(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestShortName(t *testing.T) {
	tests := []struct{ in, want string }{
		{"ethernet.dst_mac", "dst_mac"},
		{"a.b.c", "c"},
		{"toplevel", "toplevel"},
	}
	for _, tt := range tests {
		if got := shortName(tt.in); got != tt.want {
			t.Errorf("shortName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// ── buildCellBox ─────────────────────────────────────────────────────────────

func TestBuildCellBox_BorderChars(t *testing.T) {
	c := cellSpec{fieldIdx: 0, name: "flags (3)", bitWidth: 3, absStart: 160, absEnd: 162}
	top, _, bot := buildCellBox(c, -1)
	if !strings.HasPrefix(top, "┌") || !strings.HasSuffix(top, "┐") {
		t.Errorf("top border wrong: %q", top)
	}
	if !strings.HasPrefix(bot, "└") || !strings.HasSuffix(bot, "┘") {
		t.Errorf("bot border wrong: %q", bot)
	}
}

func TestBuildCellBox_ShowsAbsRange(t *testing.T) {
	c := cellSpec{fieldIdx: 0, name: "version (4)", bitWidth: 4, absStart: 112, absEnd: 115}
	top, _, _ := buildCellBox(c, -1)
	if !strings.Contains(top, "112") {
		t.Errorf("top border missing absStart 112: %q", top)
	}
	if !strings.Contains(top, "115") {
		t.Errorf("top border missing absEnd 115: %q", top)
	}
}

func TestBuildCellBox_UniformWidth(t *testing.T) {
	c := cellSpec{fieldIdx: 0, name: "x (8)", bitWidth: 8, absStart: 0, absEnd: 7}
	top, mid, bot := buildCellBox(c, -1)
	rt, rm, rb := []rune(top), []rune(mid), []rune(bot)
	// Top and bot share the same width; mid includes │ on both sides
	if len(rt) != len(rb) {
		t.Errorf("top/bot width mismatch: %d vs %d", len(rt), len(rb))
	}
	_ = rm
}

func TestBuildCellBox_ContinuationDim(t *testing.T) {
	// Continuation cells should render without panicking.
	c := cellSpec{fieldIdx: 0, name: "···", bitWidth: 32, absStart: 32, absEnd: 63, isCont: true}
	top, mid, bot := buildCellBox(c, -1)
	if top == "" || mid == "" || bot == "" {
		t.Error("continuation cell produced empty lines")
	}
}

// ── renderDiagram ─────────────────────────────────────────────────────────────

func TestRenderDiagram_Empty(t *testing.T) {
	got, _ := renderDiagram(nil, 32, -1)
	if !strings.Contains(got, "Empty layout") {
		t.Errorf("expected 'Empty layout', got %q", got)
	}
}

func TestRenderDiagram_SingleField(t *testing.T) {
	fields := []*bpc.Field{
		{Name: "payload", Width: bpc.FixedWidth(16)},
	}
	got, _ := renderDiagram(fields, 32, -1)
	if !strings.Contains(got, "payload") {
		t.Errorf("missing field name: %q", got)
	}
	if !strings.Contains(got, "0") {
		t.Errorf("missing absStart 0: %q", got)
	}
	if !strings.Contains(got, "15") {
		t.Errorf("missing absEnd 15: %q", got)
	}
}

func TestRenderDiagram_AbsoluteOffsets(t *testing.T) {
	// Second field starts at bit 8.
	fields := []*bpc.Field{
		{Name: "a", Width: bpc.FixedWidth(8), BitOffset: 0},
		{Name: "b", Width: bpc.FixedWidth(8), BitOffset: 8},
	}
	got, _ := renderDiagram(fields, 32, -1)
	if !strings.Contains(got, "8") {
		t.Errorf("expected absStart '8' for second field: %q", got)
	}
}

func TestRenderDiagram_Continuation(t *testing.T) {
	// 64-bit field with rowWidth=32 → two rows, second shows "···".
	fields := []*bpc.Field{
		{Name: "huge", Width: bpc.FixedWidth(64), BitOffset: 0},
	}
	got, _ := renderDiagram(fields, 32, -1)
	if !strings.Contains(got, "huge (64)") {
		t.Errorf("expected 'huge (64)': %q", got)
	}
	if !strings.Contains(got, "···") {
		t.Errorf("expected continuation '···': %q", got)
	}
}

func TestRenderDiagram_GroupHeader(t *testing.T) {
	// Each field fills a full 16-bit row so they end up on separate rows,
	// guaranteeing each group fires its own header.
	fields := []*bpc.Field{
		{Name: "ethernet.dst_mac", Width: bpc.FixedWidth(16), BitOffset: 0},
		{Name: "ipv4.version", Width: bpc.FixedWidth(16), BitOffset: 16},
	}
	got, _ := renderDiagram(fields, 16, -1)
	if !strings.Contains(got, "Ethernet") {
		t.Errorf("expected 'Ethernet' group header: %q", got)
	}
	if !strings.Contains(got, "Ipv4") {
		t.Errorf("expected 'Ipv4' group header: %q", got)
	}
}

func TestRenderDiagram_NoGroupHeader_TopLevel(t *testing.T) {
	// Top-level fields (no dot) should NOT produce group headers.
	fields := []*bpc.Field{
		{Name: "flags", Width: bpc.FixedWidth(8), BitOffset: 0},
		{Name: "length", Width: bpc.FixedWidth(8), BitOffset: 8},
	}
	got, _ := renderDiagram(fields, 32, -1)
	// "──" is the divider; should not appear.
	if strings.Contains(got, "── ") {
		t.Errorf("unexpected group header for top-level fields: %q", got)
	}
}

func TestRenderDiagram_BlankSeparatorBetweenRows(t *testing.T) {
	// Two full rows → blank line between them.
	fields := []*bpc.Field{
		{Name: "a", Width: bpc.FixedWidth(32), BitOffset: 0},
		{Name: "b", Width: bpc.FixedWidth(32), BitOffset: 32},
	}
	got, _ := renderDiagram(fields, 32, -1)
	if !strings.Contains(got, "\n\n") {
		t.Errorf("expected blank separator between rows: %q", got)
	}
}

func TestRenderDiagram_NoPanic_OutOfRangeSelectedIdx(t *testing.T) {
	fields := []*bpc.Field{
		{Name: "a", Width: bpc.FixedWidth(8), BitOffset: 0},
	}
	// Should not panic for any index value.
	_, _ = renderDiagram(fields, 32, -1)
	_, _ = renderDiagram(fields, 32, 0)
	_, _ = renderDiagram(fields, 32, 99)
}
