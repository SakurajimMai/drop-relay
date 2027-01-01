const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const read = file => fs.readFileSync(path.join(__dirname, 'static', file), 'utf8');
const key = 'A'.repeat(43);
function makeApp() {
  const elements = new Map();
  const document = {
    addEventListener() {},
    getElementById(id) {
      if (!elements.has(id)) {
        elements.set(id, {
          parentElement: { style: {} },
          removeAttribute(name) { delete this[name]; }
        });
      }
      return elements.get(id);
    }
  };
  const ctx = vm.createContext({ document, location: { origin: 'https://relay.example' } });
  ctx.window = ctx;
  for (const file of ['js/qrcode.js', 'js/app.js']) vm.runInContext(read(file), ctx, { filename: file });
  ctx.ViApp.activateModal = ctx.ViApp.deactivateModal = () => {};
  return ctx;
}

test('web sharing loads its encoder locally and never calls the QR API', () => {
  const html = read('index.html');
  const encoder = html.indexOf('src="/js/qrcode.js');
  assert.ok(encoder >= 0 && encoder < html.indexOf('src="/js/app.js'));
  for (const file of ['js/app.js', 'js/relay.js', 'js/p2p.js']) {
    assert.doesNotMatch(read(file), /\/api\/qr/);
  }
});

test('a private QR contains the full share URL, with no key in the modal caption', () => {
  const { document, ViApp, qrcode } = makeApp();
  const img = document.getElementById('qrModalImg');
  const copy = document.getElementById('qrModalCopyLinkBtn');
  for (const kind of ['pan', 'img', 'txt']) {
    const url = ViApp.shareUrlFor(kind, 'A2BC34', key);
    assert.equal(url, 'https://relay.example/' + kind + '?code=A2BC34#key=' + key);
    ViApp.showQRModal({ url });
    const expected = qrcode(0, 'M');
    expected.addData(url, 'Byte');
    expected.make();
    assert.match(img.src, /^data:image\/gif;base64,/);
    assert.equal(img.src, expected.createDataURL(6, 24));
    assert.ok(!document.getElementById('qrModalSub').textContent.includes(key));
    let copied;
    ViApp.copyText = text => { copied = text; };
    copy.onclick();
    assert.equal(copied, url);
    ViApp.closeQRModal();
    assert.equal(img.src, undefined);
    assert.equal(copy.onclick, null);
  }
});

test('encoder failures clear stale QR images and preserve manual sharing', () => {
  const ctx = makeApp();
  const img = ctx.document.getElementById('qrModalImg');
  const url = ctx.ViApp.shareUrlFor('txt', '1234', key);
  const good = ctx.qrcode;
  for (const unavailable of [undefined, () => { throw Error('unavailable'); }]) {
    ctx.qrcode = good;
    assert.ok(ctx.ViApp.renderQR(img, 'https://relay.example/p2p?connect=123456'));
    assert.match(img.src, /^data:image\/gif;base64,/);
    assert.equal(img.parentElement.style.display, '');
    ctx.qrcode = unavailable;
    ctx.ViApp.showQRModal({ url });
    assert.equal(img.src, undefined);
    assert.equal(img.parentElement.style.display, 'none');
    let copied;
    ctx.ViApp.copyText = text => { copied = text; };
    ctx.document.getElementById('qrModalCopyLinkBtn').onclick();
    assert.equal(copied, url);
  }
});
