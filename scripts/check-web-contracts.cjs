// Fail on undocumented v1 browser routes or drift in checkout fields.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const read = file => fs.readFileSync(file, 'utf8');
const spec = require('yaml').parse(read('docs/api/openapi.yaml'));
const paths = Object.keys(spec.paths);
let routes = 0;
for (const [,route] of read('cmd/website/main.go').matchAll(/mux\.Handle(?:Func)?\("(\/api\/v1\/[^"]+)"/g)) {
  if (/^\/api\/v1\/(mobile\/|local\/|payments\/demo-capture\/)/.test(route)) continue;
  assert(paths.some(p => route.endsWith('/') ? p.startsWith(route) : p === route), route);
  routes++;
}
const fields = body => Array.from(body.matchAll(/json:"(\w+)/g), m => m[1]);
const schema = spec.components.schemas;
const api = read('internal/transport/api/handler.go');
const quote = read('internal/transport/api/checkout_quote.go');
const models = read('internal/domain/commerce/models.go')+'\n'+read('internal/domain/commerce/quote.go');
const struct = name => models.split('type '+name+' struct {')[1].split('\n}')[0];
function covers(body, properties) {
  const keys = fields(body);
  assert(keys.length);
  for (const name of keys) assert(Object.hasOwn(properties,name),'Missing field '+name);
}
covers(api.split('func (h *Handler) checkout(')[1].split('if !decodeJSON')[0], schema.CheckoutRequest.properties);
covers(struct('Cart'),schema.WebCartResponse.properties.data.properties);
covers(struct('CartItem'),schema.WebCartResponse.properties.data.properties.items.items.properties);
covers(struct('WishlistItem'),schema.WebWishlistResponse.properties.data.items.properties);
for(const [path,operations] of Object.entries(spec.paths)){
 if(path.startsWith('/api/v1/mobile/')) continue;
 for(const operation of Object.values(operations)){
   const schemes=operation.security||[];
   if(schemes.some(s=>'cookieSession' in s)&&schemes.some(s=>'csrfHeader' in s)){
     assert(schemes.some(s=>'cookieSession' in s && 'csrfHeader' in s),path);
   }
 }
}
covers(struct('AddressInput'),schema.CheckoutRequest.properties.address.properties);
covers(struct('Order'),schema.WebOrderResponse.properties.data.properties);
covers(struct('CheckoutQuote')+struct('CheckoutDelivery'),schema.CheckoutQuoteResponse.properties.data.properties);
const params = spec.paths['/api/v1/checkout/quote'].get.parameters.map(p=>p.name);
for(const [,name] of quote.matchAll(/Query\(\)\.Get\("(\w+)"\)/g)) assert(params.includes(name),name);
const autosave=spec.paths['/api/v1/seller/products/autosave'].post;
covers(read('internal/transport/api/seller_studio.go').split('func (h *Handler) ProductAutosave')[1].split('if !decodeJSON')[0],autosave.requestBody.content['application/json'].schema.properties);
console.log(routes,'web registrations covered. Checkout, quote, order and seller draft fields passed.');
