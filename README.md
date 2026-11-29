# goflow2-opnsense

A small fork of [netsampler/goflow2](https://github.com/netsampler/goflow2)
(upstream README: [README-upstream.md](README-upstream.md)) that adds optional
in-process **GeoIP / ASN enrichment** to the main collector, so a single
container can export JSON flows already enriched with:

- `src_as` / `dst_as` — Autonomous System numbers
- `src_as_org` / `dst_as_org` — ASN owner organisation names
- `src_country` / `dst_country` — ISO 3166 country codes

The upstream `cmd/enricher` binary is deliberately **not** used: piping the
collector into it requires a cross-binary protobuf decode whose message types
do not carry producer-mapped custom fields (e.g. fields injected via a
`--mapping` file), so mapped fields would be silently dropped. This fork
wraps the producer instead, leaving all mapped fields intact.

The enrichment only adds the fields it resolves — addresses outside the
databases (RFC1918, unassigned) are left untouched, so record structure is
stable.

## Usage

```yml
[Container]
Image=ghcr.io/sebasdoes/goflow2-opnsense:v1
Exec=--listen netflow://:2055 --mapping /etc/goflow2/mapping.yaml --db.asn /etc/goflow2/GeoLite2-ASN.mmdb --db.country /etc/goflow2/GeoLite2-Country.mmdb
```

Mounts (read-only): the `--mapping` file defining any custom producer fields,
a MaxMind GeoLite2-ASN database, and a country database (GeoLite2-Country,
or a GeoLite2-City database — its country subtree works for ISO lookups).

Gotcha if you use a `--mapping` file: string-valued fields must have a
`render` rule in the mapping, otherwise unknown-field strings render as hex:

```yaml
formatter:
  render:
    src_as_org: string
    dst_as_org: string
    src_country: string
    dst_country: string
```

## Differences vs upstream (same commit base)

- `pkg/goflow2/geoenrich` — producer wrapper: MaxMind lookups + field
  injection via the existing `MapCustom` unknown-field plumbing.
- `pkg/goflow2/config` — `-db.asn` / `-db.country` flags.
- `pkg/goflow2/app` — wiring (after the metrics wrapper, before the collector).
- `producer/proto/render_probe_test.go` — regression test proving string
  rendering of mapped fields.
- Upstream Actions workflows were replaced with a single tag-triggered
  GHCR build (this image's GHCR package is kept public).
- License: upstream BSD 3-Clause applies; fork changes follow upstream terms
  plus Apache-2.0 where the Dockerfile labels require one.
