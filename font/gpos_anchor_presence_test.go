package font

import "testing"

func TestBaseAnchorPresenceDistinguishesNullFromOrigin(t *testing.T) {
	// One base, two classes: a real origin anchor at offset6 and NULL.
	data := []byte{0, 1, 0, 6, 0, 0, 0, 1, 0, 0, 0, 0}
	records := map[uint16]BaseRecord{}
	parseBaseArray(data, 0, []uint16{7}, 2, records)
	record := records[7]
	if len(record.AnchorPresent) != 2 || !record.AnchorPresent[0] || record.AnchorPresent[1] {
		t.Fatalf("NULL and origin anchors conflated: %+v", record)
	}
}
