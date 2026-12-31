// Runs web/memfs.js as tabs of a browser do, in node, on stand-ins for the
// browser's store, locks and channel (TestMemfs). It prints what is wrong.
import { readFileSync } from "node:fs";
import vm from "node:vm";

const source = readFileSync(new URL("../web/memfs.js", import.meta.url), "utf8");
const sleep = (ms) => new Promise((done) => setTimeout(done, ms));

// later and cancel are the pages' setTimeout and clearTimeout, and the
// stand-ins', and pending the timers still to come.
const pending = new Set();
const later = (f, ms) => {
	const t = setTimeout(() => { pending.delete(t); f(); }, ms);
	pending.add(t);
	return t;
};
const cancel = (t) => { pending.delete(t); clearTimeout(t); };

const stored = new Map(); // what the browser keeps, by path
let full = false; // whether it refuses to keep more
const held = new Set(); // the names of the locks
const channels = new Set();

// indexedDB is as much of the browser's as memfs.js asks for.
const request = (result) => {
	const r = { result };
	later(() => r.onsuccess());
	return r;
};
const database = {
	transaction() {
		const tx = {}, changes = [];
		let refusal = null;
		tx.objectStore = () => ({
			put(r) { if (full) refusal = "QuotaExceededError"; else changes.push(() => stored.set(r.path, r)); },
			delete(p) { changes.push(() => stored.delete(p)); },
			getAll(range) { return request([...stored.values()].filter((r) => !range || (r.path >= range[0] && r.path <= range[1]))); },
		});
		later(() => {
			tx.error = refusal;
			if (refusal) { tx.onabort?.(); return; }
			for (const c of changes) c();
			tx.oncomplete?.();
		});
		return tx;
	},
};

// tab opens a tab; its close lets its locks go, and nothing more.
async function tab({ storage = true, locks = true } = {}) {
	const mine = new Set();
	const page = {
		console: { log() {}, warn() {} }, setTimeout: later, clearTimeout: cancel, TextDecoder, Uint8Array,
		addEventListener() {},
		indexedDB: { open() { if (!storage) throw new Error("SecurityError"); return request(database); } },
		IDBKeyRange: { bound: (lo, hi) => [lo, hi] },
		navigator: locks ? { locks: { async request(name, _, got) {
			if (held.has(name)) return got(null);
			held.add(name); mine.add(name);
			await got({ name });
			held.delete(name); mine.delete(name);
		} } } : {},
		BroadcastChannel: class {
			constructor() { channels.add(this); }
			postMessage(data) { for (const c of channels) if (c !== this) later(() => c.onmessage({ data })); }
		},
	};
	vm.runInContext(source, vm.createContext(page));
	const told = [];
	page.memfs.onRefused = (p, why) => told.push(p + " " + why);
	await page.memfs.mount();
	const call = (name, ...args) => new Promise((ok, no) => page.fs[name](...args, (e, v) => (e ? no(e) : ok(v))));
	return {
		memfs: page.memfs, told, call, pid: page.process.pid,
		async write(p, text) {
			const fd = await call("open", p, 1 | 64 | 512, 0o600), data = Buffer.from(text);
			await call("write", fd, data, 0, data.length, null);
			await call("close", fd);
		},
		read: (p) => { const d = page.memfs.get(p); return d && Buffer.from(d).toString(); },
		close() { for (const n of mine) held.delete(n); },
	};
}

function check(what, got, want) {
	if (got !== want) console.log(`${what}: ${got}, want ${want}`);
}
// settle waits until the tabs have nothing left to do: changes are stored
// 300 ms after they are made, and a busy machine takes its time over it.
async function settle() {
	for (let i = 0; i < 1000; i++) {
		await sleep(10);
		if (pending.size === 0) return;
	}
	console.log("the tabs are still busy after 10 s");
}

const a = await tab(), b = await tab();
if (a.pid === b.pid) console.log("two tabs have one process number");

// What one tab writes the other has, with its time, and what it deletes.
await a.write("/home/user/x", "one");
await settle();
check("the other tab's file", b.read("/home/user/x"), "one");
check("its time", (await b.call("stat", "/home/user/x")).mtimeMs, (await a.call("stat", "/home/user/x")).mtimeMs);
await a.call("rename", "/home/user/x", "/home/user/y");
await a.write("/tmp/x", "not kept");
await settle();
check("a renamed file", b.read("/home/user/x"), undefined);
check("under its new name", b.read("/home/user/y"), "one");
check("what is kept", [...stored.keys()].join(), "/home/user/y");

// A file only read is not written again.
stored.get("/home/user/y").data = Buffer.from("two");
await b.call("close", await b.call("open", "/home/user/y", 0, 0));
await settle();
check("a file that was read", Buffer.from(stored.get("/home/user/y").data).toString(), "two");

// A lock is its tab's until the tab lets it go or ends, and a file is
// claimed as the store has it, if it does.
await a.write("/home/user/d.lock", "/");
await a.write("/home/user/d.t", "1");
const letGo = a.memfs.hold("/home/user/d.lock");
await settle();
check("a lock that is held", await b.memfs.claim("/home/user/d.lock"), null);
a.close();
stored.get("/home/user/d.t").data = Buffer.from("2");
const claimed = await b.memfs.claim("/home/user/d.lock");
check("a lock of a tab that ended", typeof claimed, "function");
check("the file with it", b.read("/home/user/d.t"), "2");
letGo();
await b.call("unlink", "/home/user/d.t");
claimed();
await b.call("unlink", "/home/user/d.lock");
const c = await tab(); // reads the store before the files are gone from it
await settle();
check("a lock whose file is gone", await c.memfs.claim("/home/user/d.lock"), null);
await settle();
check("locks held", held.size, 0);

// What the browser refuses is told once, and stored when there is room.
full = true;
await a.write("/home/user/z", "1");
await a.write("/home/user/w", "1");
await settle();
await a.write("/home/user/z", "2");
await settle();
check("refusals told", a.told.join(), "/home/user/z QuotaExceededError");
full = false;
await a.write("/home/user/y", "3");
await settle();
check("stored later", Buffer.from(stored.get("/home/user/z").data).toString() + stored.has("/home/user/w"), "2true");
full = true;
await a.write("/home/user/z", "4");
await settle();
check("refusals told after that", a.told.length, 2);
full = false;

// A page that is given no storage works, and says so.
const none = await tab({ storage: false, locks: false });
await none.write("/home/user/v", "1");
await settle();
check("without storage", none.told.length, 1);
check("without locks", none.memfs.hold("/home/user/v"), null);
check("without locks", await none.memfs.claim("/home/user/v"), null);
