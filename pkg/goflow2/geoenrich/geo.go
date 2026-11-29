// Package geoenrich wraps goflow2 producers to add MaxMind GeoIP/ASN
// enrichment (country ISO code, ASN number, ASN organisation) to every
// produced flow, before formatting. Fields are injected through the
// existing protobuf-unknown-field plumbing so mapped custom fields
// (e.g. in_bytes) pass untouched.
package geoenrich

import (
	"encoding/binary"
	"fmt"
	"net"

	"github.com/oschwald/geoip2-golang"

	"github.com/netsampler/goflow2/v3/producer"
	protoproducer "github.com/netsampler/goflow2/v3/producer/proto"
)

// fieldCfg describes one enrichment field injected via MapCustom.
// For struct fields (SrcAs/DstAs) Destination alone suffices; for unknown
// protobuf fields Destination is the render name and ProtoIndex the
// protobuf slot (must also exist in the mapping file so it renders).
type fieldCfg struct {
	destination string
	protoIndex  int32
	protoType   protoproducer.ProtoType
}

var (
	// SrcAs/DstAs are existing protobuf struct fields: set directly.
	srcAsCfg  = protoproducer.MapConfigBase{Destination: "SrcAs", Endianness: protoproducer.BigEndian, ProtoType: protoproducer.ProtoVarint}
	dstAsCfg  = protoproducer.MapConfigBase{Destination: "DstAs", Endianness: protoproducer.BigEndian, ProtoType: protoproducer.ProtoVarint}
	// Country + org names ride the protobuf-unknown path with the same
	// indices upstream's enricher pb uses for countries (1000/1001);
	// org names get 1002/1003. Their names must be declared in the
	// mapping file (formatter protobuf list) to render with those names.
	srcCountryCfg = protoproducer.MapConfigBase{Destination: "src_country", ProtoIndex: 1000, ProtoType: protoproducer.ProtoString}
	dstCountryCfg = protoproducer.MapConfigBase{Destination: "dst_country", ProtoIndex: 1001, ProtoType: protoproducer.ProtoString}
	srcOrgCfg     = protoproducer.MapConfigBase{Destination: "src_as_org", ProtoIndex: 1002, ProtoType: protoproducer.ProtoString}
	dstOrgCfg     = protoproducer.MapConfigBase{Destination: "dst_as_org", ProtoIndex: 1003, ProtoType: protoproducer.ProtoString}
)

// GeoProducer decorates a producer with GeoIP/ASN enrichment.
type GeoProducer struct {
	producer.ProducerInterface
	asnDb     *geoip2.Reader
	countryDb *geoip2.Reader
}

// WrapGeoProducer opens the MaxMind databases and wraps the producer.
// Databases stay closed only if their path is empty.
func WrapGeoProducer(inner producer.ProducerInterface, dbASNPath, dbCountryPath string) (*GeoProducer, error) {
	w := &GeoProducer{ProducerInterface: inner}
	if dbASNPath != "" {
		db, err := geoip2.Open(dbASNPath)
		if err != nil {
			return nil, fmt.Errorf("geoenrich: open ASN db: %w", err)
		}
		w.asnDb = db
	}
	if dbCountryPath != "" {
		db, err := geoip2.Open(dbCountryPath)
		if err != nil {
			return nil, fmt.Errorf("geoenrich: open country/city db: %w", err)
		}
		w.countryDb = db
	}
	return w, nil
}

// Close releases the database handles.
func (p *GeoProducer) Close() {
	if p.asnDb != nil {
		_ = p.asnDb.Close()
	}
	if p.countryDb != nil {
		_ = p.countryDb.Close()
	}
	p.ProducerInterface.Close()
}

// Produce enriches every message then delegates.
func (p *GeoProducer) Produce(msg interface{}, args *producer.ProduceArgs) ([]producer.ProducerMessage, error) {
	msgs, err := p.ProducerInterface.Produce(msg, args)
	if err != nil {
		return msgs, err
	}
	for _, m := range msgs {
		if pm, ok := m.(*protoproducer.ProtoProducerMessage); ok {
			p.enrich(pm)
		}
	}
	return msgs, nil
}

func (p *GeoProducer) enrich(pm *protoproducer.ProtoProducerMessage) {
	if pm == nil {
		return
	}
	src := netIP(pm.SrcAddr)
	dst := netIP(pm.DstAddr)

	if p.asnDb != nil {
		if entry, err := p.asnDb.ASN(src); err == nil {
			org := entry.AutonomousSystemOrganization
			_ = pm.MapCustom("src_as", uint32BE(uint32(entry.AutonomousSystemNumber)), &srcAsCfg)
			_ = pm.MapCustom("src_as_org", []byte(org), &srcOrgCfg)
		}
		if entry, err := p.asnDb.ASN(dst); err == nil {
			org := entry.AutonomousSystemOrganization
			_ = pm.MapCustom("dst_as", uint32BE(uint32(entry.AutonomousSystemNumber)), &dstAsCfg)
			_ = pm.MapCustom("dst_as_org", []byte(org), &dstOrgCfg)
		}
	}
	if p.countryDb != nil {
		if entry, err := p.countryDb.Country(src); err == nil && entry.Country.IsoCode != "" {
			_ = pm.MapCustom("src_country", []byte(entry.Country.IsoCode), &srcCountryCfg)
		}
		if entry, err := p.countryDb.Country(dst); err == nil && entry.Country.IsoCode != "" {
			_ = pm.MapCustom("dst_country", []byte(entry.Country.IsoCode), &dstCountryCfg)
		}
	}
}

// uint32BE encodes a number as big-endian bytes for DecodeUNumber.
func uint32BE(v uint32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, v)
	return b
}

func netIP(b []byte) net.IP {
	ip := make(net.IP, len(b))
	copy(ip, b)
	return ip
}
