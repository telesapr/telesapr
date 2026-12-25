// memfs.js: the in-memory file system telesapr-web reads and writes in
// a browser. Go's js/wasm port calls globalThis.fs in the shape of
// node's callback API (syscall/fs_js.go); wasm_exec.js puts in a stub
// that refuses every call unless a fs is there before it loads.
// Files are byte arrays by absolute path; directories are implied.
// What is under /home/ is kept across visits in IndexedDB: memfs.mount()
// reads it back before the program starts, and changes are written a
// moment after they are made. Each tab has the files in a memory of its
// own; what one writes there it tells the others over a BroadcastChannel.
"use strict";
(() => {
	const files = new Map(); // path -> Uint8Array
	const times = new Map(); // path -> when it was written, in ms
	const set = (p, data, time = Date.now()) => { files.set(p, data); times.set(p, time); };
	const drop = (p) => { times.delete(p); return files.delete(p); };
	const fds = new Map(); // fd -> {path, pos, wrote}
	let nextFD = 10;
	const C = { O_RDONLY: 0, O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_EXCL: 128, O_TRUNC: 512, O_APPEND: 1024, O_DIRECTORY: 65536 };
	const err = (code) => { const e = new Error(code); e.code = code; return e; };
	const norm = (p) => (p.startsWith("/") ? p : "/" + p).replace(/\/+/g, "/");
	const isDir = (p) => { const d = p.endsWith("/") ? p : p + "/"; for (const k of files.keys()) if (k.startsWith(d)) return true; return p === "/"; };
	const stat = (p) => {
		const f = files.get(p), dir = !f && isDir(p);
		if (!f && !dir) return null;
		const t = f ? times.get(p) : Date.now();
		return { dev: 0, ino: 0, mode: dir ? 0o40755 : 0o100644, nlink: 1, uid: 0, gid: 0, rdev: 0,
			size: f ? f.length : 0, blksize: 4096, blocks: 0, atimeMs: t, mtimeMs: t, ctimeMs: t,
			isDirectory: () => dir };
	};
	const decoder = new TextDecoder("utf-8");
	let line = "";
	const out = (buf) => {
		line += decoder.decode(buf);
		const nl = line.lastIndexOf("\n");
		if (nl >= 0) { console.log(line.substring(0, nl)); line = line.substring(nl + 1); }
		return buf.length;
	};
	// Persistence: the files under /home/ in an IndexedDB store, by path.
	const KEPT = "/home/";
	const dirty = new Set(); // paths to write or delete
	const refused = new Set(); // paths the browser would not store, tried again with the next
	let db = null, flushTimer = 0, channel = null;
	let heard = new Set(); // paths other tabs told of while the store was read; null once it is
	const touch = (p) => {
		if (!p.startsWith(KEPT)) return;
		dirty.add(p);
		if (!flushTimer) flushTimer = setTimeout(flush, 300);
	};
	// refuse notes that p is not stored, and tells the program, once until
	// all that was refused is stored.
	const refuse = (p, why) => {
		console.warn("memfs: could not store " + p, why);
		if (!refused.size && memfs.onRefused) memfs.onRefused(p, String(why));
		refused.add(p);
	};
	// keep stores p as it is now, or deletes it there. The transaction is
	// committed at once: one left open is lost when the page goes.
	const keep = async (p) => {
		const data = files.get(p), time = times.get(p);
		await new Promise((resolve) => {
			if (!db) { refuse(p, "it gives this page no storage"); resolve(); return; }
			try {
				const tx = db.transaction("files", "readwrite");
				const store = tx.objectStore("files");
				if (data) store.put({ path: p, data, time }); else store.delete(p);
				tx.oncomplete = () => { refused.delete(p); resolve(); };
				tx.onabort = () => { refuse(p, tx.error); resolve(); };
				if (tx.commit) tx.commit();
			} catch (e) { refuse(p, e); resolve(); }
		});
		if (channel) channel.postMessage({ path: p, data, time });
	};
	const flush = () => {
		clearTimeout(flushTimer);
		flushTimer = 0;
		const paths = new Set([...dirty, ...refused]);
		dirty.clear();
		return Promise.all([...paths].map(keep));
	};
	// refresh reads again what the store has under names that start so,
	// which a tab may have written as it closed, telling nobody.
	const refresh = (start) => new Promise((resolve) => {
		if (!db) { resolve(); return; }
		const all = db.transaction("files").objectStore("files").getAll(IDBKeyRange.bound(start, start + "\uffff"));
		all.onsuccess = () => {
			for (const p of [...files.keys()]) if (p.startsWith(start)) drop(p);
			for (const r of all.result) set(r.path, r.data, r.time);
			resolve();
		};
		all.onerror = () => resolve();
	});
	// lock asks for the lock of a file, which the browser lets go when the
	// tab ends, however it does. It resolves to the function that gives it
	// back, once what the tab wrote is stored, or to null if another tab
	// has it.
	const lock = (p) => new Promise((resolve) => {
		navigator.locks.request("telesapr-fs:" + p, { ifAvailable: true }, (l) => {
			if (!l) { resolve(null); return null; }
			return new Promise((free) => resolve(() => flush().then(free)));
		}).catch(() => resolve(null));
	});
	globalThis.memfs = {
		put(path, bytes) { path = norm(path); set(path, bytes); touch(path); },
		get(path) { return files.get(norm(path)); },
		remove(path) { path = norm(path); drop(path); touch(path); },
		list(prefix) { return [...files.keys()].filter((k) => k.startsWith(prefix || "/")); },
		// mount opens the store and reads the kept files; it resolves
		// when they are in. Without IndexedDB (a private window, say) it
		// resolves at once and nothing is kept.
		mount() {
			try {
				channel = new BroadcastChannel("telesapr-fs");
				channel.onmessage = ({ data: m }) => {
					if (heard) heard.add(m.path);
					if (dirty.has(m.path)) return; // this tab's is newer
					if (m.data) set(m.path, m.data, m.time); else drop(m.path);
				};
			} catch (e) { console.warn("memfs: tabs can't tell each other of files", e); }
			return new Promise((resolve) => {
				let open;
				try { open = indexedDB.open("telesapr-fs", 1); } catch (e) { console.warn("memfs: no storage", e); resolve(false); return; }
				open.onupgradeneeded = () => open.result.createObjectStore("files", { keyPath: "path" });
				open.onerror = () => { console.warn("memfs: no storage", open.error); resolve(false); };
				open.onsuccess = () => {
					const d = open.result;
					const all = d.transaction("files").objectStore("files").getAll();
					all.onsuccess = () => {
						for (const r of all.result) if (!files.has(r.path) && !heard.has(r.path)) set(r.path, r.data, r.time || 0);
						heard = null;
						db = d;
						resolve(true);
					};
					all.onerror = () => resolve(false);
				};
			});
		},
		flush,
		// onRefused, if set, is called with the path and the reason when
		// the browser would not store a file.
		onRefused: null,
		// hold takes the lock of a file this tab has just made, whose name
		// no other has, and gives the function that lets it go; null in a
		// browser that has no locks.
		hold(path) {
			if (!navigator.locks) return null;
			touch(path);
			const held = lock(path);
			return () => { held.then((free) => { if (free) free(); }); };
		},
		// claim takes the lock of a file a tab that ended left, and reads
		// the file again, and those named as it is but for the extension,
		// as that tab left them. It resolves to the function that lets it
		// go, or to null if the file is some tab's still, or gone.
		async claim(path) {
			const free = navigator.locks ? await lock(path) : null;
			if (!free) return null;
			await refresh(path.replace(/\.[^./]*$/, "."));
			if (files.has(path)) return free;
			free();
			return null;
		},
	};
	addEventListener("pagehide", flush);
	globalThis.fs = {
		constants: C,
		writeSync(fd, buf) { return out(buf); },
		open(path, flags, mode, cb) {
			path = norm(path);
			let wrote = false;
			if (!files.has(path)) {
				if (!(flags & C.O_CREAT)) { if (isDir(path)) { const fd = nextFD++; fds.set(fd, { path, pos: 0 }); cb(null, fd); return; } cb(err("ENOENT")); return; }
				set(path, new Uint8Array(0));
				wrote = true;
			} else if (flags & C.O_EXCL && flags & C.O_CREAT) { cb(err("EEXIST")); return; }
			if (flags & C.O_TRUNC) { set(path, new Uint8Array(0)); wrote = true; }
			const fd = nextFD++;
			fds.set(fd, { path, pos: flags & C.O_APPEND ? files.get(path).length : 0, wrote });
			cb(null, fd);
		},
		close(fd, cb) { const f = fds.get(fd); fds.delete(fd); if (f && f.wrote) touch(f.path); cb(null); },
		fstat(fd, cb) { const f = fds.get(fd); const s = f && stat(f.path); s ? cb(null, s) : cb(err("EBADF")); },
		stat(path, cb) { const s = stat(norm(path)); s ? cb(null, s) : cb(err("ENOENT")); },
		lstat(path, cb) { this.stat(path, cb); },
		readdir(path, cb) {
			const d = norm(path).replace(/\/?$/, "/"), names = new Set();
			for (const k of files.keys()) if (k.startsWith(d)) names.add(k.substring(d.length).split("/")[0]);
			cb(null, [...names]);
		},
		read(fd, buffer, offset, length, position, cb) {
			const f = fds.get(fd); if (!f) { cb(err("EBADF")); return; }
			const data = files.get(f.path) || new Uint8Array(0);
			const at = position === null ? f.pos : position;
			const n = Math.max(0, Math.min(length, data.length - at));
			buffer.set(data.subarray(at, at + n), offset);
			if (position === null) f.pos += n;
			cb(null, n);
		},
		write(fd, buf, offset, length, position, cb) {
			if (fd === 1 || fd === 2) { cb(null, out(buf.subarray(offset, offset + length))); return; }
			const f = fds.get(fd); if (!f) { cb(err("EBADF")); return; }
			const at = position === null ? f.pos : position;
			const old = files.get(f.path) || new Uint8Array(0), end = Math.max(old.length, at + length);
			const data = end > old.length ? new Uint8Array(end) : old;
			if (data !== old) data.set(old);
			data.set(buf.subarray(offset, offset + length), at);
			set(f.path, data);
			f.wrote = true;
			if (position === null) f.pos += length;
			cb(null, length);
		},
		mkdir(path, perm, cb) { cb(null); },
		fsync(fd, cb) { const f = fds.get(fd); if (f) touch(f.path); cb(null); },
		unlink(path, cb) { const p = norm(path); if (drop(p)) { touch(p); cb(null); } else cb(err("ENOENT")); },
		rename(from, to, cb) {
			from = norm(from); to = norm(to);
			const d = files.get(from), t = times.get(from);
			if (!d) { cb(err("ENOENT")); return; }
			drop(from); set(to, d, t);
			touch(from); touch(to);
			cb(null);
		},
		ftruncate(fd, length, cb) { const f = fds.get(fd); const d = files.get(f.path); set(f.path, d.slice(0, length)); f.wrote = true; cb(null); },
		truncate(path, length, cb) { const d = files.get(norm(path)); set(norm(path), d.slice(0, length)); touch(norm(path)); cb(null); },
		chmod(p, m, cb) { cb(null); }, chown(p, u, g, cb) { cb(null); }, fchmod(fd, m, cb) { cb(null); },
		fchown(fd, u, g, cb) { cb(null); }, lchown(p, u, g, cb) { cb(null); }, utimes(p, a, m, cb) { cb(null); },
		link(p, l, cb) { cb(err("ENOSYS")); }, symlink(p, l, cb) { cb(err("ENOSYS")); },
		readlink(p, cb) { cb(err("EINVAL")); }, rmdir(p, cb) { cb(null); },
	};
	// path.resolve, which syscall.Open calls, is node's; a browser has
	// none, and every path here is absolute already.
	globalThis.path = globalThis.path || { resolve: (p) => norm(p) };
	// The process number is in the names of files that tabs make side by
	// side, so each tab has one of its own.
	globalThis.process = globalThis.process || { pid: 1 + Math.floor(Math.random() * 2 ** 30), ppid: 0, cwd: () => "/", chdir() {}, getuid: () => -1, getgid: () => -1, geteuid: () => -1, getegid: () => -1, getgroups() { throw err("ENOSYS"); }, umask() { return 0o22; } };
})();
