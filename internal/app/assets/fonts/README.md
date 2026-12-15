# Embedded text faces

Both clients load these static TrueType faces without a network request. The interface and chat use Lato, with Inter at its 14 pt optical setting as an alternative, Noto Sans SC for Chinese, and supplemental Korean and Arabic glyphs. Code defaults to IBM Plex Mono. JetBrains Mono is also available offline. Both use the same CJK fallback. Operating-system fonts supply any remaining glyphs in user content.

| Face | Original source | Local input | License |
| --- | --- | --- | --- |
| Lato 400 / 500 / 600 | [Lato Regular, Medium and SemiBold](https://github.com/google/fonts/tree/main/ofl/lato) | `lato-400.ttf`, `lato-500.ttf`, `lato-600.ttf` and `lato.txt` | [OFL](OFL-lato.txt) |
| IBM Plex Mono 400 | [IBMPlexMono-Regular.ttf](https://github.com/google/fonts/tree/main/ofl/ibmplexmono) | `ibm-plex-mono.ttf` | [OFL](OFL-Plex.txt) |
| Inter 4.001, 400 / 500 / 600 | [Inter variable](https://github.com/google/fonts/tree/main/ofl/inter) | `inter.ttf` and `inter.txt` | [OFL](OFL-inter.txt) |
| Woody Noto SC 400 / 500 | [Noto Sans SC 2.004 variable](https://github.com/google/fonts/tree/main/ofl/notosanssc) | `noto-sc.ttf` and `noto-sc.txt` | [OFL](OFL-noto-sc.txt) |
| JetBrains Mono 2.211, 400 | [JetBrains Mono variable](https://github.com/google/fonts/tree/main/ofl/jetbrainsmono) | `jetbrains-mono.ttf` and `jetbrains-mono.txt` | [OFL](OFL-jetbrains-mono.txt) |
| Woody Sans KR 400 | [@ibm/plex-sans-kr 1.1.0](https://registry.npmjs.org/@ibm/plex-sans-kr/-/plex-sans-kr-1.1.0.tgz) | `plex-sans-kr.tgz` | [OFL](OFL-Plex.txt) |
| Woody Sans Arabic 400 | [@ibm/plex-sans-arabic 1.1.0](https://registry.npmjs.org/@ibm/plex-sans-arabic/-/plex-sans-arabic-1.1.0.tgz) | `plex-sans-arabic.tgz` | [OFL](OFL-Plex.txt) |

The Lato and IBM Plex Mono files are unmodified. The variable faces are converted to static weights. The Chinese subset requests GB 2312, CJK punctuation, fullwidth ASCII and additional characters from the Go sources and UI catalogs. The Noto and IBM subsets are renamed. Both IBM archives contain the same license. The Arabic subset retains the shaping tables.

To rebuild, save the upright TTF and its adjacent `OFL.txt` from each Google Fonts directory under the local names above, alongside the two IBM tarballs. Use Python 3 and `fonttools==4.61.1`. Run `python3 internal/app/assets/fonts/rebuild.py /path/to/inputs`. The script checks every SHA-256 digest before use and rejects missing UI glyphs. The build and tests use the checked-in TTFs.

## Optional fonts

The Typography dialog can download [Atkinson Hyperlegible](OFL-atkinsonhyperlegible.txt), [Fira Mono](OFL-firamono.txt) and [DM Mono](OFL-dmmono.txt) from [Google Fonts](https://github.com/google/fonts/tree/main/ofl). The links on the names lead to their licenses. Each download requires a click. [The picker](../typefaces.go) specifies the filenames, size limit and SHA-256 hashes. Review the upstream license and digest together before updating a file. An unexpected response or changed file fails verification.

The cache lives in a `fonts` directory beside each client's appearance settings. The application verifies cached fonts again on launch without contacting a server. Resetting the selection keeps the cache. Removing the cache while the app is closed makes unavailable selections fall back to built-in faces on restart. System fonts are unaffected.
