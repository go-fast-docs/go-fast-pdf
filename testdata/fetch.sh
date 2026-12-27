#!/usr/bin/env bash
# Copyright 2025-2026 Andrew O'Shei
# SPDX-License-Identifier: Apache-2.0
#
# Downloads the public test corpus into a cache outside the repository.
#
# Nothing fetched here is committed. testdata/corpus-public-tune.json and
# testdata/corpus-public-held.json (one file per set) list the files by
# SHA-256, so a test knows whether the file it finds in the cache is the
# one that was scored. Sources are pinned to a commit where the
# source has commits, and to a hash where it is a single archive.
#
#   testdata/fetch.sh            fetch the corpus that is scored
#   testdata/fetch.sh pdfjs      fetch one source (pdfjs, pdfium, govdocs)
#   testdata/fetch.sh soak       fetch the files that only the soak test reads
#   testdata/fetch.sh pubsec     fetch files encrypted for a certificate, with
#                                their keys (needs openssl)
#
# Cache: $GOFASTPDF_CACHE, or ~/.cache/gofastpdf-corpus. The scored files
# are in one tree per set, dev/<source>/ (the tuning set) and
# heldout/<source>/ (the held-out set), chosen by each file's hash as the
# manifest chooses it, so that listing the tuning files never shows a
# held-out file's name. A source fetched before the cache was split by set
# (in <source>/) is moved into the two trees and not downloaded again.
# An archive that is already in $GOFASTPDF_ARCHIVES is taken from there
# and not downloaded; its hash is checked all the same.
# Needs: git, curl, tar, unzip, sha256sum.
#
# Every program is run through "contained" (contain.sh): a time limit, a
# limit on the size of any file it writes, and no process left behind.
# Archives are checked for their unpacked size before they are unpacked,
# and work directories are removed however the script ends.
set -euo pipefail
. "$(dirname "$0")/contain.sh"

cache=${GOFASTPDF_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/gofastpdf-corpus}
case $cache in
/*/*) ;;
*)
	echo "the cache directory must be an absolute path below another directory, not '$cache'" >&2
	exit 1
	;;
esac
mkdir -p "$cache"
agent="gofastpdf-corpus-fetch"

# Work directories live beside the cache, not in the system's temporary
# directory, which on many machines is held in memory. Whatever happens,
# they are removed when the script ends.
remove_work() { find "${cache:?}" -maxdepth 1 -type d -name '.work.*' -exec rm -rf {} +; }
trap remove_work EXIT
workdir() { mktemp -d "$cache/.work.XXXXXX"; }

# replace_dir <dir>: empty a directory of the cache before refilling it.
replace_dir() {
	case $1 in
	"$cache"/?*) ;;
	*)
		echo "refusing to replace '$1': it is not inside the cache" >&2
		exit 1
		;;
	esac
	rm -rf -- "$1"
	mkdir -p "$1"
}

# place <source> <dir>: move the files of a directory (not those whose
# names begin with a dot) into the trees of their sets, replacing what the
# trees held of the source. A file is held
# out where the first four bytes of its SHA-256, as a number, are a
# multiple of three (labelPublicFile in public_corpus_test.go); else it is
# of the tuning set.
place() {
	local dev=$cache/dev/$1 held=$cache/heldout/$1 f sum
	replace_dir "$dev"
	replace_dir "$held"
	find "$2" -maxdepth 1 -type f ! -name '.*' -print0 | while IFS= read -r -d '' f; do
		sum=$(sha256sum <"$f")
		if (((16#${sum:0:8}) % 3 == 0)); then
			mv -- "$f" "$held/"
		else
			mv -- "$f" "$dev/"
		fi
	done
}

# migrate <source> <marker>: a source fetched whole into <source>/, as
# before the cache was split by set, is moved into the trees of the sets.
# One fetched in part is removed.
migrate() {
	local old=$cache/$1
	[ -d "$old" ] || return 0
	if [ -f "$old/$2" ] && [ ! -f "$cache/dev/$1/$2" ]; then
		place "$1" "$old"
		touch "$cache/dev/$1/$2"
	fi
	case $old in
	"$cache"/?*) rm -rf -- "$old" ;;
	esac
}

# The largest download is under 500 MB and the corpus unpacks to 300 MB.
max_download_mb=1024
max_unpacked_bytes=$((2 * 1024 * 1024 * 1024))

# download <url> <file>: an archive that is at hand is copied.
download() {
	local have=${GOFASTPDF_ARCHIVES:-}/${1##*/}
	if [ -n "${GOFASTPDF_ARCHIVES:-}" ] && [ -f "$have" ]; then
		cp "$have" "$2"
		return
	fi
	fetch "$@"
}
fetch() {
	contained 1800 "$max_download_mb" curl -fsSL -A "$agent" --max-time 1700 \
		--max-filesize $((max_download_mb * 1024 * 1024)) -o "$2" "$1"
}

# check_size <bytes> <what>: refuse an archive that would unpack too large.
check_size() {
	if [ "$1" -gt "$max_unpacked_bytes" ]; then
		echo "$2 would unpack to $1 bytes, more than the limit of $max_unpacked_bytes" >&2
		exit 1
	fi
}

# Mozilla pdf.js regression files: about a thousand small PDFs, each added
# for a parser or rendering bug. Good for robustness, not typical documents.
# Terms: the pdf.js repository is Apache-2.0; its test files come from bug
# reports and are of mixed origin. Used for testing only, not redistributed.
pdfjs_commit=74b5f3eed80e1449356758c6153f7de788bc5c47
fetch_pdfjs() {
	migrate pdfjs ".done-$pdfjs_commit"
	[ -f "$cache/dev/pdfjs/.done-$pdfjs_commit" ] && return
	local work
	work=$(workdir)
	git -C "$work" init -q
	git -C "$work" remote add origin https://github.com/mozilla/pdf.js
	git -C "$work" sparse-checkout set --no-cone 'test/pdfs/*.pdf'
	contained 1800 "$max_download_mb" git -C "$work" fetch -q --depth 1 --filter=blob:none origin "$pdfjs_commit"
	contained 1800 "$max_download_mb" git -C "$work" checkout -q FETCH_HEAD
	check_size "$(du -sb "$work/test/pdfs" | cut -f1)" "the pdf.js test files"
	mkdir "$work/pdfs"
	cp "$work"/test/pdfs/*.pdf "$work/pdfs"/
	place pdfjs "$work/pdfs"
	touch "$cache/dev/pdfjs/.done-$pdfjs_commit"
}

# PDFium test resources: forms, annotations, encryption, damaged files.
# Terms: BSD-3-Clause (PDFium). Used for testing only, not redistributed.
# The archive is generated per request and its bytes are not stable, so
# it is pinned by commit; each file's hash is in the corpus manifest.
pdfium_commit=68f43efa71ac66ba843ba286bb76d075aa1c49df
fetch_pdfium() {
	migrate pdfium ".done-$pdfium_commit"
	[ -f "$cache/dev/pdfium/.done-$pdfium_commit" ] && return
	local work
	work=$(workdir)
	download "https://pdfium.googlesource.com/pdfium/+archive/$pdfium_commit/testing/resources.tar.gz" "$work/resources.tar.gz"
	check_size "$(tar -tzvf "$work/resources.tar.gz" | awk '{ s += $3 } END { print s + 0 }')" "the PDFium archive"
	mkdir "$work/x"
	contained 600 512 tar -xzf "$work/resources.tar.gz" -C "$work/x"
	mkdir "$work/flat"
	# Flatten: directory separators become double underscores.
	(cd "$work/x" && find . -type f -iname '*.pdf' -print0) | while IFS= read -r -d '' f; do
		f=${f#./}
		cp "$work/x/$f" "$work/flat/${f//\//__}"
	done
	place pdfium "$work/flat"
	touch "$cache/dev/pdfium/.done-$pdfium_commit"
}

# GovDocs1, thread 000: about a thousand files collected from .gov sites,
# of which roughly a quarter are PDF. Ordinary documents from many
# producers: reports, forms, slides, scans.
# Terms: public documents of United States government sites, published by
# Digital Corpora for research. Used for testing only, not redistributed.
govdocs_sha256=7fb4673ac1905a3ed16a9c5780a70c729c3abc575b06c155b7042b91fa5946aa
fetch_govdocs() {
	migrate govdocs1-000 .done
	[ -f "$cache/dev/govdocs1-000/.done" ] && return
	local work
	work=$(workdir)
	govdocs_thread 000 "$govdocs_sha256" "$work" "$work/pdfs"
	place govdocs1-000 "$work/pdfs"
	remove_work_now "$work"
	touch "$cache/dev/govdocs1-000/.done"
}

# govdocs_thread <number> <sha256 of the archive> <work directory> <dir>:
# unpacks the PDFs of a thread into a directory.
govdocs_thread() {
	download "https://downloads.digitalcorpora.org/corpora/files/govdocs1/zipfiles/$1.zip" "$3/$1.zip"
	echo "$2  $3/$1.zip" | sha256sum --check --quiet
	check_size "$(unzip -Zt "$3/$1.zip" | awk '{ print $3 }')" "the GovDocs archive $1"
	contained 600 512 unzip -q -j "$3/$1.zip" '*.pdf' -d "$4"
}

# remove_work_now <work directory>: the archives are large and there may
# be more to come: one is removed when it has been read and not when the
# script ends.
remove_work_now() {
	case $1 in
	"$cache"/.work.*) rm -rf -- "$1" ;;
	esac
}

# Further threads of GovDocs1, for the soak test alone (soak_test.go).
# Their files are read, each under a time limit and a memory ceiling, and
# are never scored: they are in directories named soak-*, which the
# scored corpus leaves out. About 230 PDFs each.
soak_threads="
001 bb3d9c7a68c00b5da108a5614efd2922b53604a6824324f6ab392282d786e384
002 ebfa5ad237ef8271b92ba043470003ea63464b80f481c1b87e8cc27dfc63de91
003 d51fa1f5a9182639211609e16dd746d36dec9268068cdf277f0741914456bddb
004 a9a217af7e8069ccb5f4f9df4ee97fb4479e4e880602bdfc91a8003065302a23
005 14e83d59c359f4e9fce42a954d5f106993c38f1058070b9f69e7c4b9c5e74a66
006 2f3807411eacfe710c2a13d380c71524266d8a1e98ade13862542cb1174ba342
"
fetch_soak() {
	local n sum dest work
	while read -r n sum; do
		dest=$cache/soak-govdocs1-$n
		if [ -n "$n" ] && [ ! -f "$dest/.done" ]; then
			work=$(workdir)
			replace_dir "$dest"
			govdocs_thread "$n" "$sum" "$work" "$dest"
			remove_work_now "$work"
			touch "$dest/.done"
		fi
	done <<<"$soak_threads"
}

# Four files of PDFBox's tests, encrypted for a certificate by programs
# other than PDFBox, and the two keystores that open them: what proves
# that the public-key security handler derives the key as the format
# says (TestPublicKeyFiles). Apache License 2.0; used for testing only,
# not redistributed. The keystores are PKCS #12, which the standard
# library of Go does not read: openssl writes their keys as PEM. They go
# into .pubsec, which the scored corpus and the soak leave out.
pdfbox_commit=47d20cb71934f3fc7f048f6a36969a378a9062e0
pubsec_files="
AESkeylength128.pdf 4c9633e68c8a6ece14bc79ae997d44b24868d38d2beea182314807b51d925b7b
AESkeylength256.pdf a6701f87b613013d960c740efe52ca7fb2ae61e52a109b0bbaee4affffe26d72
AES128ExposedMeta.pdf 998e95a72db2ae5c89dcec07be00530cc4ad75df1ae82e27357f8ce735be690f
AES256ExposedMeta.pdf c8dbdfb034d7deb98f2d2b05d63228db1336a26bfe7c74ecd1e60400cae1ee21
PDFBOX-4421-keystore.pfx f03a7bcf0a7f68b2919111d286c7a407bc05b875e4a045428a16f351ee2b9d63
PDFBOX-5249.p12 f1e393fcd5dd497b600defb122352f0acc02b52d0095c0bb8e948d4fc8c9c1e6
"
fetch_pubsec() {
	local dest=$cache/.pubsec
	[ -f "$dest/.done-$pdfbox_commit" ] && return
	local work name sum
	work=$(workdir)
	while read -r name sum; do
		if [ -n "$name" ]; then
			download "https://raw.githubusercontent.com/apache/pdfbox/$pdfbox_commit/pdfbox/src/test/resources/org/apache/pdfbox/encryption/$name" "$work/$name"
			echo "$sum  $work/$name" | sha256sum --check --quiet
		fi
	done <<<"$pubsec_files"
	# The keystores' passwords are those of PDFBox's tests. Old keystores
	# are encrypted with RC2, which OpenSSL 3 reads only with -legacy.
	keystore() { # keystore <file> <password> <pem>
		contained 60 16 openssl pkcs12 -in "$work/$1" -nocerts -nodes -passin "pass:$2" -out "$work/$3" 2>/dev/null ||
			contained 60 16 openssl pkcs12 -legacy -in "$work/$1" -nocerts -nodes -passin "pass:$2" -out "$work/$3"
	}
	keystore PDFBOX-4421-keystore.pfx 'w!z%C*F-JaNdRgUk' PDFBOX-4421.pem
	keystore PDFBOX-5249.p12 '' PDFBOX-5249.pem
	replace_dir "$dest"
	cp "$work"/*.pdf "$work"/*.pem "$dest/"
	touch "$dest/.done-$pdfbox_commit"
}

sources=("$@")
[ ${#sources[@]} -eq 0 ] && sources=(pdfjs pdfium govdocs)
for s in "${sources[@]}"; do
	echo "fetching $s into $cache" >&2
	"fetch_$s"
done
for d in "$cache"/dev/*/ "$cache"/heldout/*/ "$cache"/soak-*/; do
	if [ -d "$d" ]; then
		printf '%6d files  %s\n' "$(find "$d" -maxdepth 1 -iname '*.pdf' | wc -l)" "$d"
	fi
done
