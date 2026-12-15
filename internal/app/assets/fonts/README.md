# Offline typefaces

Both native apps register these static faces at startup. The regular build uses the checked-in TrueType files and needs no font downloads.

| Face | Input archive | Changes | License |
| --- | --- | --- | --- |
| Geist 400, 600 | [@fontsource/geist 5.3.1](https://registry.npmjs.org/@fontsource/geist/-/geist-5.3.1.tgz) | Latin WOFF decoded to TTF | [SIL OFL 1.1](OFL-Geist.txt) |
| Geist Mono 400 | [@fontsource/geist-mono 5.3.1](https://registry.npmjs.org/@fontsource/geist-mono/-/geist-mono-5.3.1.tgz) | Latin WOFF decoded to TTF | [SIL OFL 1.1](OFL-GeistMono.txt) |
| Woody Sans SC 400, 500 | [@ibm/plex-sans-sc 1.1.0](https://registry.npmjs.org/@ibm/plex-sans-sc/-/plex-sans-sc-1.1.0.tgz) | IBM Plex Sans SC subset, renamed to respect the reserved name Plex | [SIL OFL 1.1](OFL-SC.txt) |

The Chinese subset requests GB 2312, CJK punctuation, fullwidth ASCII and non-ASCII characters found in the Go sources. Unavailable glyphs fall back to installed fonts. Code uses Geist Mono for Latin and Woody Sans SC for Chinese comments.

To regenerate, save the three archives above as `geist.tgz`, `geist-mono.tgz` and `plex-sans-sc.tgz` in one directory. With Python 3 and `fonttools==4.61.1`, run `python3 internal/app/assets/fonts/rebuild.py /path/to/archives`. The script verifies SHA-256 before reading each archive.
