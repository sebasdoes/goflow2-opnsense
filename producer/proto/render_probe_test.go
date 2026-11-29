package protoproducer

import (
	"encoding/binary"
	"testing"

	"gopkg.in/yaml.v3"
	"google.golang.org/protobuf/encoding/protowire"

	flowpb "github.com/netsampler/goflow2/v3/pb"
)

const probeYaml = `
formatter:
  fields:
    - src_addr
    - src_as
    - src_country
    - src_as_org
  render:
    src_country: string
    src_as_org: string
  protobuf:
    - name: src_country
      index: 1000
      type: string
    - name: src_as_org
      index: 1002
      type: string
`

// TestRenderProbe checks that mapped string fields render as strings,
// not hex, when the render rule is set in the mapping file.
func TestRenderProbe(t *testing.T) {
	var pc ProducerConfig
	if err := yaml.Unmarshal([]byte(probeYaml), &pc); err != nil {
		t.Fatalf("yaml: %v", err)
	}
	mcfg, err := pc.Compile()
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	msg := &ProtoProducerMessage{}
	msg.FlowMessage = flowpb.FlowMessage{SrcAddr: []byte{129, 2, 69, 160}}
	msg.formatter = mcfg.GetFormatter()

	// country (1000) and org (1002) as protobuf unknown bytes
	unk := protowire.AppendString(protowire.AppendTag(nil, 1000, protowire.BytesType), "GB")
	unk = protowire.AppendString(protowire.AppendTag(unk, 1002, protowire.BytesType), "Test ASN Org")
	msg.ProtoReflect().SetUnknown(unk)

	// SrcAs 64512 through MapCustom (struct-field path)
	be := make([]byte, 4)
	binary.BigEndian.PutUint32(be, 64512)
	cfgB := &MapConfigBase{Destination: "SrcAs", Endianness: BigEndian, ProtoType: ProtoVarint}
	if err := MapCustom(msg, be, cfgB); err != nil {
		t.Fatalf("mapcustom src_as: %v", err)
	}

	out := msg.FormatMessageReflectJSON("")
	t.Logf("rendered: %s", out)
	if !contains(out, `"src_country":"GB"`) {
		t.Errorf("src_country not rendered as string: %s", out)
	}
	if !contains(out, `"src_as_org":"Test ASN Org"`) {
		t.Errorf("src_as_org not rendered as string: %s", out)
	}
	if !contains(out, `"src_as":64512`) {
		t.Errorf("src_as not rendered: %s", out)
	}
}

func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
