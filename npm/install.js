#!/usr/bin/env node

const { execFileSync } = require("child_process");
const { createHash } = require("crypto");
const { createWriteStream, createReadStream, mkdirSync, existsSync, unlinkSync, chmodSync } = require("fs");
const { get } = require("https");
const { join } = require("path");

const pkg = require("./package.json");
const VERSION = pkg.version;
const REPO = "hariharen9/kessler";
const MAX_REDIRECTS = 5;
const TIMEOUT_MS = 30000;

const PLATFORM_MAP = {
    darwin: "darwin",
    linux: "linux",
    win32: "windows",
};

const ARCH_MAP = {
    x64: "amd64",
    arm64: "arm64",
};

function getBinaryName() {
    return process.platform === "win32" ? "kessler.exe" : "kessler";
}

function getArchiveName() {
    const platform = PLATFORM_MAP[process.platform];
    const arch = ARCH_MAP[process.arch];
    if (!platform || !arch) {
        console.error(`Unsupported platform: ${process.platform} ${process.arch}`);
        process.exit(1);
    }
    const ext = process.platform === "win32" ? "zip" : "tar.gz";
    return `kessler_${VERSION}_${platform}_${arch}.${ext}`;
}

function getReleaseBaseUrl() {
    return `https://github.com/${REPO}/releases/download/v${VERSION}`;
}

function fetchBuffer(url, redirects = 0) {
    return new Promise((resolve, reject) => {
        if (redirects > MAX_REDIRECTS) {
            return reject(new Error("Too many HTTP redirects"));
        }
        const req = get(url, { timeout: TIMEOUT_MS }, (res) => {
            if (res.statusCode === 301 || res.statusCode === 302 || res.statusCode === 307 || res.statusCode === 308) {
                res.resume();
                return fetchBuffer(res.headers.location, redirects + 1).then(resolve).catch(reject);
            }
            if (res.statusCode !== 200) {
                res.resume();
                return reject(new Error(`HTTP ${res.statusCode} for ${url}`));
            }
            const chunks = [];
            res.on("data", (c) => chunks.push(c));
            res.on("end", () => resolve(Buffer.concat(chunks)));
            res.on("error", reject);
        });
        req.on("timeout", () => req.destroy(new Error(`Request timed out: ${url}`)));
        req.on("error", reject);
    });
}

function downloadFile(url, dest, redirects = 0) {
    return new Promise((resolve, reject) => {
        if (redirects > MAX_REDIRECTS) {
            return reject(new Error("Too many HTTP redirects"));
        }
        const req = get(url, { timeout: TIMEOUT_MS }, (res) => {
            if (res.statusCode === 301 || res.statusCode === 302 || res.statusCode === 307 || res.statusCode === 308) {
                res.resume();
                return downloadFile(res.headers.location, dest, redirects + 1).then(resolve).catch(reject);
            }
            if (res.statusCode !== 200) {
                res.resume();
                return reject(new Error(`Download failed: HTTP ${res.statusCode}`));
            }
            const file = createWriteStream(dest);
            res.pipe(file);
            file.on("finish", () => {
                file.close();
                resolve();
            });
            file.on("error", reject);
        });
        req.on("timeout", () => req.destroy(new Error(`Download timed out: ${url}`)));
        req.on("error", reject);
    });
}

function sha256File(filePath) {
    return new Promise((resolve, reject) => {
        const hash = createHash("sha256");
        const stream = createReadStream(filePath);
        stream.on("data", (d) => hash.update(d));
        stream.on("end", () => resolve(hash.digest("hex")));
        stream.on("error", reject);
    });
}

async function verifyChecksum(archivePath, archiveName, baseUrl) {
    const buf = await fetchBuffer(`${baseUrl}/checksums.txt`);
    const lines = buf.toString("utf8").split(/\r?\n/);
    let expected = null;
    for (const line of lines) {
        const parts = line.trim().split(/\s+/);
        if (parts.length >= 2 && parts[1].replace(/^\*/, "") === archiveName) {
            expected = parts[0].toLowerCase();
            break;
        }
    }
    if (!expected) {
        throw new Error(`Checksum entry not found for ${archiveName}`);
    }
    const actual = (await sha256File(archivePath)).toLowerCase();
    if (actual !== expected) {
        throw new Error(`SHA-256 mismatch for ${archiveName}: expected ${expected}, got ${actual}`);
    }
}

async function install() {
    const binDir = join(__dirname, "bin");
    const binaryName = getBinaryName();
    const binaryPath = join(binDir, binaryName);

    if (existsSync(binaryPath)) {
        return;
    }

    mkdirSync(binDir, { recursive: true });

    const archiveName = getArchiveName();
    const baseUrl = getReleaseBaseUrl();
    const tmpFile = join(binDir, archiveName);
    const isWindows = process.platform === "win32";

    console.log(`Downloading kessler v${VERSION}...`);

    try {
        await downloadFile(`${baseUrl}/${archiveName}`, tmpFile);
        await verifyChecksum(tmpFile, archiveName, baseUrl);

        if (isWindows) {
            execFileSync("tar", ["-xf", tmpFile, "-C", binDir, binaryName]);
        } else {
            execFileSync("tar", ["-xzf", tmpFile, "-C", binDir, binaryName]);
        }

        unlinkSync(tmpFile);

        if (!isWindows) {
            chmodSync(binaryPath, 0o755);
        }

        console.log(`kessler v${VERSION} installed and verified successfully!`);
    } catch (err) {
        if (existsSync(tmpFile)) {
            try { unlinkSync(tmpFile); } catch (_) { }
        }
        console.error(`Failed to install kessler: ${err.message}`);
        console.error(`You can manually download from: https://github.com/${REPO}/releases`);
        process.exit(1);
    }
}

install();
