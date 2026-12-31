"""Build OpenWrt packages from static binaries, validating CPU, ELF class and byte order."""
import base64, gzip, io, pathlib, hashlib, tarfile, os, re, json
from pathlib import Path
import subprocess, tempfile
BASE=Path(__file__).resolve().parents[1]
NAME="luci-app-wan-telegram"
VER=(BASE/"src/VERSION").read_text().strip()
assert re.fullmatch(r"\d+\.\d+\.\d+-r\d+",VER)
ARCH="aarch64_cortex-a53"
VPN="wan-telegram-vpn"
vpnfiles={"usr/libexec/wan-tg-vless":("wan-tg-vless",0o700)}
files={
 "usr/libexec/wan-tg": ("wan-tg",0o700),
 "usr/libexec/rpcd/wan-telegram": ("rpcd.sh",0o700),
 "usr/sbin/wan-telegram": ("wan-telegram",0o700),
 "etc/init.d/wan-telegram": ("wan-telegram.init",0o755),
 "usr/share/luci/menu.d/luci-app-wan-telegram.json": ("menu.json",0o644),
 "usr/share/rpcd/acl.d/luci-app-wan-telegram.json": ("acl.json",0o644),
 "www/luci-static/resources/wan-telegram/aurora.webp": ("aurora.webp",0o644),
 "www/luci-static/resources/view/wan-telegram.js": ("wan-telegram.js",0o644),
 "etc/hotplug.d/iface/97-wan-telegram": ("97-wan-telegram",0o644),
 "usr/share/wan-telegram/COPYING": ("COPYING",0o644),
 "usr/share/wan-telegram/NOTICE": ("NOTICE",0o644),
}
CPUS={
    "arm64": (2,1,183,["aarch64_cortex-a53","aarch64_cortex-a72","aarch64_cortex-a76","aarch64_generic"]),
    "arm": (1,1,40,["arm_cortex-a7","arm_cortex-a7_neon-vfpv4","arm_cortex-a7_vfpv4",
                    "arm_cortex-a9","arm_cortex-a9_neon","arm_cortex-a9_vfpv3-d16","arm_cortex-a15_neon-vfpv4"]),
    "mips": (1,2,8,["mips_24kc","mips_mips32"]),
    "mipsle": (1,1,8,["mipsel_24kc","mipsel_74kc","mipsel_mips32"]),
    "amd64": (2,1,62,["x86_64"]),
}

def filedata(source,cpu=""):
    if source in ("wan-tg","wan-tg-vless"):
        return (BASE/"build"/cpu/source).read_bytes()
    if source=="aurora.webp":
        return (BASE/"luci"/source).read_bytes()
    if source in ("wan-telegram.js","menu.json","acl.json"):
        folder="luci"
    elif source in ("postinst","postrm"):
        folder="openwrt/control"
    elif source=="NOTICE":
        folder="licenses"
    elif source=="COPYING":
        folder="."
    else:
        folder="openwrt/files"
    raw=(BASE/folder/source).read_bytes()
    raw=raw.replace(b"\r\n",b"\n")
    if source=="wan-telegram.js":
        css="".join(line.strip() for line in (BASE/"luci/wan-telegram.css").read_text(encoding="utf-8").splitlines())
        script=raw.decode().replace("/*__DASHBOARD__*/",(BASE/"luci/dashboard.js").read_text(encoding="utf-8"))
        js="\n".join(line.strip() for line in script.splitlines() if line.strip())
        assert js.count("'__CSS__'")==1
        english=json.loads((BASE/"luci/i18n/en.json").read_text(encoding="utf-8"))
        # Intern each translated phrase once. The JavaScript in the source
        # tree keeps its readable Russian keys, even when reused many times.
        keys=list(dict.fromkeys(re.findall(r"\btr\('([^']+)'\)",js)))
        missing=set(keys)-set(english)
        if missing or len(re.findall(r"\btr\(",js))!=len(re.findall(r"\btr\('([^']+)'\)",js)):
            raise ValueError(f"Unresolved translations: {missing}")
        indices={key:i for i,key in enumerate(keys)}
        js=re.sub(r"\btr\('([^']+)'\)",lambda m:f"tr({indices[m.group(1)]})",js)
        catalog=[[key,english[key]] for key in keys]
        icon=base64.b64encode((BASE/"luci/wan-pulse.png").read_bytes()).decode()
        js=js.replace("'__EN__'",json.dumps(catalog,ensure_ascii=False,separators=(",",":")))
        js=js.replace("__LOGO__","data:image/png;base64,"+icon)
        raw=js.replace("'__CSS__'",json.dumps(css,ensure_ascii=False)).encode()
    return raw
def tar(items,dirs=False):
    entries=dict(items)
    if dirs:
        for key in items:
            for d in pathlib.PurePosixPath(key).parents:
                if str(d)!=".": entries[str(d)]=(None,0o755)
    b=io.BytesIO()
    with tarfile.open(fileobj=b,mode="w",format=tarfile.GNU_FORMAT) as t:
        for path,(data,mode) in sorted(entries.items()):
            assert not path.startswith("/") and ".." not in path
            ti=tarfile.TarInfo("./"+path)
            ti.uid=ti.gid=0
            ti.mtime=int(os.getenv("SOURCE_DATE_EPOCH","1798579000")) if path.endswith(".js") else 1767225600
            ti.mode=mode
            if data is None:ti.type=tarfile.DIRTYPE
            else:ti.size=len(data)
            t.addfile(ti,None if data is None else io.BytesIO(data))
    return gzip.compress(b.getvalue(),compresslevel=9,mtime=0)
def apk_package(target, name, arch, data, depends, desc):
    with tempfile.TemporaryDirectory() as tmp:
        stage=Path(tmp)/"root"
        for path,(raw,mode) in data.items():
            f=stage/path
            f.parent.mkdir(parents=True,exist_ok=True)
            f.write_bytes(raw)
            f.chmod(mode)
        args=["apk","mkpkg","--files",str(stage),"--output",str(target)]
        for field in ("name:"+name,"version:"+VER,"arch:"+arch,"description:"+desc,
                      "license:GPL-3.0-or-later","depends:"+depends.replace(",","")):
            args.extend(["--info",field])
        if name==NAME:
            for hook,source in (("post-install","postinst"),("post-upgrade","postinst"),("post-deinstall","postrm")):
                script=Path(tmp)/source
                script.write_bytes(filedata(source))
                args.extend(["--script",hook+":"+str(script)])
        subprocess.run(args,check=True)
        subprocess.run(["apk","verify","--allow-untrusted",str(target)],check=True)

def prepare(contents,cpu):
    data={}
    for path,(source,mode) in contents.items():
        raw=filedata(source,cpu)
        if source in ("wan-tg","wan-tg-vless"):
            bits,endian,machine,_=CPUS[cpu or "arm64"]
            assert raw[:6]==b"\x7fELF"+bytes([bits,endian])
            assert int.from_bytes(raw[18:20],"little" if endian==1 else "big")==machine
        else:
            assert not re.search(rb'\d{5,16}:[\w-]{25,96}|vless://|[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}',raw)
        data[path]=(raw,mode)
    return data

def package(dest,name,data,compressed,arch,fmt):
    size=sum(len(v[0]) for v in data.values())
    depends="libc, busybox, ca-bundle, curl, mwan3, luci-base, rpcd" if name==NAME else "libc, ca-bundle, "+NAME
    desc="WAN Pulse - Telegram startup, outage and WAN failover notifications for mwan3" if name==NAME else "Optional VLESS transport for WAN Pulse notifications"
    target=dest/f"{name}_{VER}_{arch}.{fmt}"
    if fmt=="apk":
        apk_package(target,name,arch,data,depends,desc)
    else:
        write_ipk(target,name,arch,compressed,depends,desc,size)
    payload=target.read_bytes()
    print(target.name,len(payload),size)
    return dict(bytes=len(payload),installed=size,sha256=hashlib.sha256(payload).hexdigest())

def write_ipk(target,name,arch,compressed,depends,desc,size):
    control=f"""Package: {name}
Version: {VER}
Architecture: {arch}
Depends: {depends}
Maintainer: AKFeed
Section: luci
License: GPL-3.0-or-later
Installed-Size: {size}
Description: {desc}
"""
    metadata={"control":(control.encode(),0o644)}
    if name==NAME:
        for f in ["postinst","postrm"]:
            metadata[f]=(filedata(f),0o755)
    ipk=tar({"debian-binary":(b"2.0\n",0o644),"control.tar.gz":(tar(metadata),0o644),"data.tar.gz":(compressed,0o644)})
    target.write_bytes(ipk)

if __name__=="__main__":
    import sys
    out=Path(sys.argv[1]) if len(sys.argv)>1 else BASE/"dist"
    out.mkdir(exist_ok=True,parents=True)
    formats=["ipk","apk"] if "--all" in sys.argv else ["ipk"]
    targets={fmt:{} for fmt in formats}
    local=len(sys.argv)<3
    for cpu,(_,_,_,arches) in CPUS.items():
        enabled=[arch for arch in arches if not local or arch==ARCH]
        if not enabled: continue
        for name,contents in ((NAME,files),(VPN,vpnfiles)):
            data=prepare(contents,"" if local else cpu)
            # All matching opkg architectures share the same data archive.
            compressed=tar(data,True)
            for arch in enabled:
                for fmt in formats:
                    targets[fmt].setdefault(arch,{})[name]=package(out,name,data,compressed,arch,fmt)
    # 3.0.0 clients still read the top-level pair. Their 16 KiB limit also
    # applies to the complete, signed multi-platform document.
    manifest=dict(repo="AKFeed/luci-app-wan-telegram",version=VER,arch=ARCH,
                  packages=targets["ipk"][ARCH],targets=targets)
    raw=(json.dumps(manifest,separators=(",",":"),sort_keys=True)+"\n").encode()
    assert len(raw)<=16384
    (out/"manifest.json").write_bytes(raw)
