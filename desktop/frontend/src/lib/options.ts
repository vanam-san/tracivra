const domainTypes = [
  'A',
  'AAAA',
  'CNAME',
  'MX',
  'NS',
  'TXT',
  'SOA',
  'SRV',
  'CAA',
  'HTTPS',
]

export function recordTypes(isIP: boolean) {
  return (isIP ? ['PTR'] : domainTypes).map((value) => ({
    value,
    label: value,
  }))
}
