# Data Sources

## `words_vi.txt`

Merged from two sources, filtered to 2-syllable entries only (both tokens
matching `^[a-zàáạảãâầấậẩẫăằắặẳẵèéẹẻẽêềếệểễìíịỉĩòóọỏõôồốộổỗơờớợởỡùúụủũưừứựửữỳýỵỷỹđ]+$`,
lowercased, deduplicated):

- **[Hồ Ngọc Đức's Vietnamese dictionary](http://www.informatik.uni-leipzig.de/~duc/software/misc/wordlist.html)**
  — the long-standing free Vietnamese dictionary used as the basis of
  `aspell-vi` and many other open-source Vietnamese language tools.
  Retrieved via the [duyet/vietnamese-wordlist](https://github.com/duyet/vietnamese-wordlist)
  mirror (`Viet74K.txt`), licensed **GNU GPL** (the mirror is GPL-2.0; see
  its `LICENSE`).
- **Vietnamese Wiktionary** (vi.wiktionary.org), collected 2018-12-10 by Vũ
  Anh. Retrieved via the
  [undertheseanlp/dictionary](https://github.com/undertheseanlp/dictionary)
  aggregation (`dictionaries/wiktionary/words.txt`), licensed **GPL-3.0**.

A third source in the undertheseanlp aggregation (`tudientv`) was
deliberately excluded — its own README lists the author as "Chưa rõ"
(unknown), which doesn't meet the bar for a trustable source.

**License note:** both sources are GPL-licensed. This project (`wordchain-bot`)
does not currently declare its own license; if you plan to redistribute
this repository (not just run the bot as a service), check GPL
compatibility for the combined work before doing so.

**Known limitation:** even merged, these are dictionary-headword sources —
they do not include compositional Vietnamese phrases that aren't
lexicalized as standalone entries (e.g. "xát muối", lit. "rub salt", a
common idiom but not a dictionary headword in any source checked). No
static wordlist can be complete for a language with productive compounding;
see the design spec's "Open Questions" section.

## `words_en.txt`

[dwyl/english-words](https://github.com/dwyl/english-words) (`words_alpha.txt`),
filtered to `^[a-z]{2,}$`, deduplicated. See that repo for its own license
terms.
