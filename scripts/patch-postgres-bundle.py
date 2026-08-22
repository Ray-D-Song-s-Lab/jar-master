#!/usr/bin/env python3
import io
import pathlib
import sys
import tarfile


def main() -> int:
    if len(sys.argv) != 4:
        print('usage: patch-postgres-bundle.py <input.tar.gz> <output.tar.gz> <overlay-chroot-pg-backup>', file=sys.stderr)
        return 2

    input_path, output_path, overlay_path = sys.argv[1:4]
    overlay = pathlib.Path(overlay_path).read_bytes()
    member_name = None
    with tarfile.open(input_path, 'r:gz') as src:
        for member in src.getmembers():
            if member.name.endswith('/bin/chroot-pg-backup'):
                member_name = member.name
                break
        if member_name is None:
            print('PostgreSQL 安装包缺少 bin/chroot-pg-backup', file=sys.stderr)
            return 1
        with tarfile.open(output_path, 'w:gz', format=tarfile.GNU_FORMAT) as dst:
            for member in src.getmembers():
                if member.name == member_name:
                    info = tarfile.TarInfo(name=member.name)
                    info.mode = 0o755
                    info.uid = member.uid
                    info.gid = member.gid
                    info.uname = member.uname
                    info.gname = member.gname
                    info.size = len(overlay)
                    info.mtime = member.mtime
                    info.type = tarfile.REGTYPE
                    dst.addfile(info, io.BytesIO(overlay))
                    continue
                if member.isreg():
                    dst.addfile(member, src.extractfile(member))
                else:
                    dst.addfile(member)
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
