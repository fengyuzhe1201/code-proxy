import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readRoutes, serializeRoutes, validateRoutes, tunnelRoutes } from '../src/clientConfig.js'
test('client exports only online endpoints in priority order', () => {
 const endpoints = tunnelRoutes({one:{state:'online', url:'https://one.example', token:'private'}, two:{state:'stopped'}, three:{state:'online',url:'https://three.example'}},['three','one','two'].map(id=>({id,name:id})))
 assert.equal(JSON.stringify(endpoints).includes('private'),false)
 const doc = serializeRoutes(endpoints.map(e => ({ ...e, token:'private', health:{} })))
 assert.deepEqual(readRoutes(doc), endpoints.map(({name,url}) => ({name,url})))
 assert.equal(doc.includes('private'),false)
 assert.deepEqual(readRoutes(doc).map(e=>e.name),['three','one'])
 assert.throws(()=>readRoutes(JSON.stringify({version:1,endpoints,auto_start:true})))
 for (const url of ['http://a.example','https://user@a.example','https://a.example/?token=key','https://a.example/admin','https://THREE.example/']) {
  assert.throws(()=>readRoutes(JSON.stringify({version:1,endpoints:[...endpoints,{name:'bad',url}]})))
 }
})

test('draft and imported routes use the same validation', () => {
  const routes = [{ name: ' Primary ', url: 'https://ONE.example/' }]
  assert.deepEqual(validateRoutes(routes), [{ name: 'Primary', url: 'https://one.example/v1' }])
  for (const endpoints of [[], null, [...routes, { name: 'Backup', url: 'https://one.example/v1' }], [{ ...routes[0], token: 'extra' }]]) {
    assert.throws(() => validateRoutes(endpoints))
    assert.throws(() => readRoutes(JSON.stringify({ version: 1, endpoints })))
  }
})
