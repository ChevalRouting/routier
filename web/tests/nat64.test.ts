import assert from 'node:assert/strict'
import test from 'node:test'
import { nat64DraftError, nat64Payload, nat64Rows } from '../src/components/routing/NatPanelParts/nat64.ts'

test('name can be cleared and retyped without changing row identity', () => {
  const rows = nat64Rows({ public: { id: 1, interface: 'public', source: '2001:db8::/64', egress: 'isp', pool4: '192.0.2.64' } })
  const key = rows[0].key
  rows[0].name = ''
  assert.equal(rows[0].key, key)
  assert.equal(nat64DraftError(rows), 'Enter a name')
  rows[0].name = 'new-name'
  assert.equal(nat64DraftError(rows), null)
  const payload = nat64Payload(rows)
  assert.ok(payload['new-name'])
  assert.equal('key' in payload['new-name'], false)
  assert.equal('name' in payload['new-name'], false)
})

test('duplicate names are rejected before serialization loses an instance', () => {
  const rows = nat64Rows({ one: { id: 1, interface: 'public', source: '2001:db8::/64', egress: 'isp', pool4: '192.0.2.64' }, two: { id: 2, interface: 'public', source: '2001:db8:1::/64', egress: 'isp', pool4: '192.0.2.65' } })
  rows[1].name = rows[0].name
  assert.equal(nat64DraftError(rows), 'This name is already in use')
})

test('custom translation prefixes survive draft serialization', () => {
  const rows = nat64Rows({ one: { id: 1, interface: 'public', source: '2001:db8::/64', egress: 'isp', pool4: '192.0.2.64', prefix: '64:ff9b:1:1::/96' } })
  assert.equal(nat64Payload(rows).one.prefix, '64:ff9b:1:1::/96')
})
