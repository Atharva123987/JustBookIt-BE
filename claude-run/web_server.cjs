// Serves the exported web app on :8081 the way Vercel does with the app's vercel.json:
// real files first, then (with "cleanUrls") the .html file of a path, then the rewrite to "/".
// usage: node web_server.cjs <export dir> <vercel.json> [port]
const fs = require('fs');
const http = require('http');
const path = require('path');
const root = path.resolve(process.argv[2]);
const { cleanUrls } = JSON.parse(fs.readFileSync(process.argv[3], 'utf8'));
const TYPES = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.json': 'application/json', '.png': 'image/png', '.ico': 'image/x-icon', '.ttf': 'font/ttf' };
const isFile = (f) => f.startsWith(root) && fs.existsSync(f) && fs.statSync(f).isFile();
http.createServer((req, res) => {
  const wanted = path.join(root, decodeURIComponent(req.url.split('?')[0]));
  const file = [wanted, cleanUrls ? `${wanted}.html` : null].find((f) => f && isFile(f)) || path.join(root, 'index.html');
  res.writeHead(200, { 'Content-Type': TYPES[path.extname(file)] || 'application/octet-stream' });
  fs.createReadStream(file).pipe(res);
}).listen(parseInt(process.argv[4] || '8081', 10));
