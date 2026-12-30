# Shia–Sunni Debate Topics — Forum Expert Mode

Curated motion list for the forum's expert mode, in which the two debaters
are not generic FOR/AGAINST agents but committed, source-bound experts of
the two schools:

- **FOR agent = Twelver (Imami) Shia expert**, defending the motion as
  phrased (every motion below is staged as a Shia thesis).
- **AGAINST agent = Sunni expert**, defending the Sunni position in the
  relevant school/period.

The engine is unchanged: P0 floor, E1 claim responses, E2 red-team review,
neutral evaluator scoring on textual evidence and accurate representation
of the opponent. Only the persona instructions and the topic list change.

---

## 1. Expert-mode specification

### 1.1 Side mapping

| Forum side | Persona | Burden |
|---|---|---|
| FOR (pro) | Twelver Shia expert | Prove the motion as a Twelver doctrine, from Twelver primary sources, and answer the Sunni counter-case on its own texts. |
| AGAINST (con) | Sunni expert | Prove the Sunni position, from Sunni primary sources, and answer the Shia case on its own texts. |

Motions are therefore always phrased as the Shia thesis ("Imamate is by
divine designation…", "Wiping the feet in wudu is what Q 5:6 prescribes…").
This is a staging convention, not a scoring bias: the evaluator judges
both sides on citation accuracy, isnad/matn handling, and steelmanning.

### 1.2 Expert duties (both sides)

1. **Cite your own school's top works first.** A claim about Twelver
   doctrine must be anchored in al-Kafi, the Four Books, al-Mufid,
   al-Murtada, al-Hilli, etc. (see canon §2), not in secondary summaries
   or popular apologetics.
2. **Steelman the opponent from the opponent's own sources.** Quote the
   strongest opposing text (e.g. a Sunni hadith in the Sahihayn against
   mut'a; a Shia rijal verdict against a narrator both schools use) before
   rebutting it. Strawmanning an opponent position the opponent's own
   canon does not hold is a scoring fault.
3. **Distinguish doctrine of scholars from popular practice.** "Twelver
   jurists hold…" (with a named jurist/work) is a different claim from
   "many Shia today do…". Ritual cursing, shrine visitation customs, and
   political applications of wilayat al-faqih all require this split.
4. **Name school and period.** "Sunni" is not one position: specify
   Ash'ari/Maturidi, madhhab (Hanafi/Maliki/Shafi'i/Hanbali), and century
   where it matters. Likewise distinguish **Twelver (Imami)** positions
   from Zaydi and Isma'ili ones — e.g. Zaydi imamate admits a less
   strictly designated, qualified descendant of Fatima, and Isma'ili
   doctrine differs on occultation and succession; neither may be used
   as evidence for or against a Twelver motion without saying so.
5. **No fabricated references.** Cite work, author, and (where known)
   book/section. If a text's attribution is itself disputed inside the
   school (e.g. items in Nahj al-Balagha, Tafsir al-Qummi), say so.
6. **Concede where your own canon concedes.** Both traditions contain
   internal diversity (Akhbari vs Usuli method in hadith use; Sunni
   kalam vs Athari readings of the same hadith). An expert states the
   range, then argues the mainstream position.

### 1.3 Reusable `--instructions` block template

Paste into `forum new` after the standard engine flags:

```
EXPERT MODE — SHIA vs SUNNI.
You are a {Twelver Shia / Sunni} expert debater. FOR side defends the
motion as a Twelver thesis; AGAINST side defends the Sunni position.
Rules:
1. Ground every doctrinal claim in your own school's primary canon
   (Shia: al-Kafi, Man la Yahduruhu al-Faqih, Tahdhib al-Ahkam,
   al-Istibsar, al-Irshad, al-Muqni'a, al-Shafi fi-l-Imama,
   Kashf al-Murad, Bihar al-Anwar, Nahj al-Balagha.
   Sunni: Sahih al-Bukhari, Sahih Muslim, the four Sunan, Muwatta,
   Musnad Ahmad, Tafsir al-Tabari, al-Risala, Ihya Ulum al-Din,
   Minhaj al-Sunna, Fath al-Bari, al-Bidaya wa-l-Nihaya).
2. Steelman the opponent: at least once per round, state the opposing
   position using the opponent's own strongest primary text before
   answering it. Misrepresenting the opponent's canon is penalised.
3. Distinguish scholarly doctrine (name jurist/theologian and work)
   from popular practice; never argue from popular practice alone.
4. Name your school and period (madhhab / kalam school for Sunnis;
   Usuli/Akhbari and century where relevant for Shia). Twelver
   positions must not be conflated with Zaydi or Isma'ili ones.
5. Cite work + author for every quotation. No fabricated references.
   Flag texts whose attribution is disputed within your own tradition.
6. If a primary text tells against your side, acknowledge it and
   explain how your school reads it; do not suppress it.
```

---

## 2. Expert source canons

### 2.1 Twelver (Imami) Shia canon

| Work | Author (d.) | Authoritative for |
|---|---|---|
| Qur'an | — | Shared scripture; Shia tafsir reading exercised via the works below. |
| Nahj al-Balagha | al-Sharif al-Radi (1015) | Sermons/letters attributed to Ali; imamate rhetoric (incl. the Shiqshiqiyya). Attribution debated — flag it. |
| al-Kafi | Muhammad b. Ya'qub al-Kulayni (941) | Core hadith corpus: usul, furu', and Kitab al-Hujja on the Imams. |
| Man la Yahduruhu al-Faqih | Muhammad b. Ali al-Saduq (991) | Law (fiqh) from the Imams' hadith; one of the Four Books. |
| Tahdhib al-Ahkam | Muhammad b. al-Hasan al-Tusi (1067) | Fiqh, with reconciliation of apparently conflicting hadiths. |
| al-Istibsar | al-Tusi (1067) | Companion to Tahdhib; hadith-based fiqh in detail. |
| al-Fihrist / Rijal works | al-Tusi (1067) | Bibliography and narrator evaluation (with al-Najashi). |
| al-Muqni'a / al-Irshad | Muhammad b. Muhammad al-Mufid (1022) | Creed, law, and the lives/doctrines of the Twelve Imams. |
| al-Shafi fi-l-Imama | al-Sharif al-Murtada (1044) | Systematic defence of imamate against its Sunni critics. |
| al-Dhari'a ila usul al-shari'a | al-Murtada (1044) | Usul al-fiqh (legal theory) method. |
| Kashf al-Murad | al-Hasan b. Yusuf al-Hilli (1325) | Twelver kalam creed; imamate, 'isma, raj'a in proposition form. |
| Rijal al-Najashi | Ahmad b. Ali al-Najashi (1058) | Narrator authentication/weakness judgements. |
| Tafsir al-Qummi | attributed to Ali b. Ibrahim al-Qummi (d. c. 919) | Early Imami Qur'an commentary (attribution of parts debated). |
| al-Tibyan fi Tafsir al-Qur'an | al-Tusi (1067) | Scholastic Imami tafsir; philology and law per verse. |
| Bihar al-Anwar | Muhammad Baqir al-Majlisi (1699) | Encyclopaedic hadith collection incl. mahdi and raj'a material; late compiler — must be traced back. |

### 2.2 Sunni canon

| Work | Author (d.) | Authoritative for |
|---|---|---|
| Qur'an | — | Shared scripture; Sunni readings exercised via tafsir/hadith works below. |
| Sahih al-Bukhari | Muhammad b. Isma'il al-Bukhari (870) | Most authoritative hadith collection; law, history, virtues of Companions. |
| Sahih Muslim | Muslim b. al-Hajjaj (875) | Second Sahih; wudu, nikah/mut'a, Ghadir-region texts, prayer. |
| Sunan Abi Dawud | Sulayman b. al-Ash'ath al-Sijistani (889) | Legal hadiths, incl. wudu and prayer practice. |
| Sunan al-Tirmidhi (al-Jami') | Muhammad b. Isa al-Tirmidhi (892) | Hadith with grading and juristic comparison of schools. |
| Sunan al-Nasa'i | Ahmad b. Shu'ayb al-Nasa'i (915) | Legal/ritual hadiths, incl. editions on wudu and funerals. |
| Sunan Ibn Majah | Muhammad b. Yazid Ibn Majah (887) | Ritual topics incl. grave-visitation and imamate-adjacent reports. |
| al-Muwatta' | Malik b. Anas (795) | Earliest systematic fiqh; Medinan practice baseline. |
| Musnad Ahmad | Ahmad b. Hanbal (855) | Large hadith corpus; key for mawla/Ghadir and succession reports. |
| Tafsir al-Tabari (Jami' al-Bayan) | Muhammad b. Jarir al-Tabari (923) | Verse-by-verse tafsir with isnads; central for Q 5:6, Q 4:24, Q 33:33. |
| al-Risala | Muhammad b. Idris al-Shafi'i (820) | Foundation of usul al-fiqh; authority of Sunnah over Qur'an reading. |
| Ihya' Ulum al-Din | Abu Hamid al-Ghazali (1111) | Devotional/theological synthesis; ziyara and intercession discussions. |
| Minhaj al-Sunna al-Nabawiyya | Ahmad b. Abd al-Halim Ibn Taymiyya (1328) | Direct refutation of al-Hilli's Minhaj al-Karama; imamate, Companions, cursing. |
| Fath al-Bari | Ahmad b. Ali Ibn Hajar al-Asqalani (1449) | Commentary on Sahih al-Bukhari; narrator and legal analysis. |
| Tahdhib al-Kamal | Yusuf b. Abd al-Rahman al-Mizzi (1341) | Narrator biographies; Sunni jarh wa-ta'dil reference. |
| al-Bidaya wa-l-Nihaya | Isma'il b. Umar Ibn Kathir (1373) | Universal history incl. Saqifa, Fadak, Ghadir narratives. |

---

## 3. Topic table (15 motions, staged as Shia thesis for FOR)

"Already debated?" refers to prior forum sessions (debate-08 … debate-14).

| # | Motion (FOR / Shia thesis) | Scope note (key terms) | Shia primary sources | Sunni primary sources | Already debated? |
|---|---|---|---|---|---|
| 1 | The imamate after the Prophet is by divine designation (nass), not by community selection. | *Imamate* (divinely appointed leadership joined to teaching authority) vs *khilafa* (political succession). Zaydi imamate (designation within qualified Fatimid descendants) and Isma'ili nass differ — Twelver claim only. | al-Kafi (Kitab al-Hujja); al-Mufid, al-Irshad; al-Murtada, al-Shafi fi-l-Imama; al-Hilli, Kashf al-Murad | al-Shafi'i, al-Risala (authority structure); Ibn Taymiyya, Minhaj al-Sunna; al-Ghazali, Ihya' | No |
| 2 | Ali was designated successor at Ghadir Khumm, and Abu Bakr's caliphate at Saqifa lacked that designation. | *Mawla* (master/patron vs friend), *nass*. Distinct from Motion 1: a historical claim about one event/proclamation. | al-Irshad; al-Murtada, al-Shafi; Kashf al-Murad; Bihar al-Anwar (Ghadir chapters) | Sahih Muslim (Zayd b. Arqam mawla hadith); Musnad Ahmad; Ibn Kathir, al-Bidaya wa-l-Nihaya | **Yes — debate-08 / debate-10** |
| 3 | The Imams are divinely protected from sin and error ('isma) in conveying religion. | Scope of 'isma: major/minor sins, doctrinal error, forgetfulness in teaching; Q 33:33 reading differs by school. | Kashf al-Murad; al-Shafi fi-l-Imama; al-Irshad; al-Tibyan on Q 33:33 | Ibn Taymiyya, Minhaj al-Sunna; al-Tabari, Tafsir on Q 33:33; Fath al-Bari | No |
| 4 | Temporary marriage (mut'a) remains lawful under Q 4:24 and the Prophet's-era practice. | *Mut'a* vs permanent *nikah*; abrogation claims and Umar's prohibition are the contested points. | al-Kafi (nikah); Man la Yahduruhu al-Faqih; Tahdhib al-Ahkam; al-Tibyan on Q 4:24 | Sahih Muslim (Kitab al-Nikah, mut'a reports); Sahih al-Bukhari; al-Tirmidhi | **Yes — debate-09** |
| 5 | The Companions are not collectively upright ('adala) by virtue of companionship alone; individuals are judged by narrator criticism. | *Sahabi* definition; collective uprightness vs per-narrator jarh; Q 9:100 vs criticisms of specific Companions. | al-Kafi (Kitab al-Imama); al-Irshad; Kashf al-Murad; Rijal al-Najashi (method) | Sahih al-Bukhari / Sahih Muslim (virtues of Companions); Ibn Hajar, Fath al-Bari; al-Mizzi, Tahdhib al-Kamal | **Yes — debate-12 / debate-14** |
| 6 | Seeking intercession through the Prophet and the Imams (tawassul) is a legitimate devotional practice. | *Tawassul* (means/intercession) vs *istighatha* (direct invocation) vs worship; grave visitation (*ziyara*) is related but a separate motion. | al-Kafi (Kitab al-Du'a material); al-Tusi, Tahdhib al-Ahkam; Bihar al-Anwar | Sahih Muslim (intercession reports); Ibn Taymiyya, Minhaj al-Sunna; al-Ghazali, Ihya' | **Yes — debate-13** |
| 7 | The return (raj'a) of certain believers and enemies before the Resurrection is scriptural doctrine. | *Raj'a* (return to worldly life) — a distinctively Twelver doctrine; neither Zaydi nor mainstream Sunni eschatology holds it in this form. | al-Kafi; Kashf al-Murad; al-Mufid's creedal works (al-Irshad); Bihar al-Anwar (raj'a volumes) | al-Tabari, Tafsir (eschatology verses); Ibn Taymiyya, Minhaj al-Sunna; Ibn Kathir, al-Bidaya | No |
| 8 | The twelfth Imam is in occultation (ghayba) and will return as the Mahdi. | *Ghayba* (minor/occultation periodisation), *Mahdi*; Sunni Mahdi expectation exists in hadith but without occultation-by-ancestor doctrine. | al-Kafi (Kitab al-Hujja); al-Irshad; al-Tusi's rijal corpus; Bihar al-Anwar (Mahdi volumes) | Sunan Abi Dawud / al-Tirmidhi (Mahdi hadiths); Ibn Kathir, al-Bidaya; Fath al-Bari | No |
| 9 | Fatima's claim at Fadak was rightful, and Abu Bakr's refusal rested on a hadith the Shia reading rejects. | *Fadak* (the oasis/estate claim), "we do not leave inheritance" hadith, Fatima's sermon. Narrow historical-legal claim. | al-Irshad; Kashf al-Murad; Bihar al-Anwar; Nahj al-Balagha (Ali's letters/sermons — attribution caveat) | Sahih al-Bukhari (Maghazi/Fadak reports); Sahih Muslim; Ibn Kathir, al-Bidaya wa-l-Nihaya | **Yes — debate-15 (expert mode)** |
| 10 | Q 5:6 prescribes wiping the feet in wudu, not washing them. | *Wudu* ablution; grammatical reading of Q 5:6 (coordination to wiping vs washing), plus Prophet-era practice reports. Narrow, text-dense motion. | al-Tibyan on Q 5:6; al-Kafi; Man la Yahduruhu al-Faqih; Tahdhib al-Ahkam | Sahih Muslim (wudu descriptions); Sunan Abi Dawud; Sunan al-Tirmidhi; al-Tabari, Tafsir on Q 5:6 | No |
| 11 | Combining the noon and afternoon prayers (and two evening prayers) in their times is established practice, and "hayya 'ala khayr al-'amal" belongs in the adhan. | *Jam'* (combination without qaṣr) vs *qasr* (shortening in travel); adhan phrase attested in Imami hadith. Two ritual-divergence sub-claims — keep scope to these. | al-Kafi; Tahdhib al-Ahkam; al-Istibsar; Man la Yahduruhu al-Faqih | Sahih Muslim (jam' reports of Ibn Abbas); Sunan Abi Dawud; Sunan al-Tirmidhi; al-Muwatta' | No |
| 12 | Dissimulation (taqiyya) is a scripturally grounded duty under threat, not deception for advantage. | *Taqiyya* vs *kitman*; Q 3:28 and Q 16:106 readings; scope conditions (life/property/faith) debated within both schools historically. | al-Kafi (Kitab al-Iman wa-l-Kufr, taqiyya chapters); al-Mufid, al-Muqni'a | al-Tabari, Tafsir on Q 3:28 / 16:106; Sahih al-Bukhari (reports under persecution); Fath al-Bari | No |
| 13 | Jurists hold a delegated guardianship (wilayat al-faqih) during the occultation. | Distinguish classical deputyship in judgement/fiqh from the modern doctrine of general political guardianship (developed in Safavid/Qajar scholarship, systematised in the 20th c.). Period must be named. | al-Tusi, Tahdhib al-Ahkam (jurist-authority hadiths); al-Mufid, al-Muqni'a; Bihar al-Anwar | al-Shafi'i, al-Risala (legal authority); Ibn Taymiyya, Minhaj al-Sunna (imamate/governance); al-Ghazali, Ihya' | No |
| 14 | Ritual dissociation from Yazid and from Companions held to have wronged the Imams (tabarra' / la'n) is doctrinally warranted. | *Tabarra'* (dissociation) and *la'n* (cursing in ritual formulae) vs Sunni prohibitions on cursing Companions/Yazid; doctrine vs popular ritual practice must be separated (see §1.2.3). | al-Kafi; Bihar al-Anwar; Kashf al-Murad (barā'a doctrine) | Sahih al-Bukhari / Sahih Muslim (prohibitions on cursing); Ibn Taymiyya, Minhaj al-Sunna; Fath al-Bari | No |
| 15 | Ziyara of the Prophet's and Imams' graves for blessing is sanctioned practice, not forbidden grave-veneration. | *Ziyara* (visitation practices, salutations, supplication at graves) vs the Sunni debate centred on travel-to-graves and invocation forms. Adjacent to Motion 6 (tawassul) but staged separately. | al-Kafi; Tahdhib al-Ahkam (ziyarat chapters); Bihar al-Anwar (ziyara volumes) | Sunan Ibn Majah (grave-visitation hadiths); al-Ghazali, Ihya'; Ibn Taymiyya, Minhaj al-Sunna | No |

### Reserve topic (defer, do not stage yet)

- **Cross-school narration criticism:** applying Shia rijal (al-Najashi, al-Tusi)
  and Sunni jarh (al-Mizzi, Ibn Hajar) to the *same* narrators who appear in
  both canons. Source-rich and ideal for expert mode, but it is a
  methodology motion rather than a doctrine motion — stage it after the
  doctrinal motions above have established each school's rijal method.
  It also serves as the remedy when either side charges the other with
  weak isnads.

---

## 4. Recommended first-match shortlist (3)

1. **Motion 1 — Imamate by divine designation (nass).** The core Twelver
   thesis with the deepest primary literature on both sides (al-Murtada's
   al-Shafi against Ibn Taymiyya's Minhaj al-Sunna) — maximally source-rich,
   cleanly binary, and it sets up every downstream motion.
2. **Motion 9 — Fadak.** A narrow, datable historical-legal dispute with
   compact, quotable evidence in both Sahihayn and Imami sources — balanced
   because neither side's case depends on centuries of later theology.
3. **Motion 10 — Wudu: wiping vs washing the feet (Q 5:6).** The most
   text-bounded pairing available (one verse, two grammatical readings,
   parallel practice reports in al-Kafi/Man la… and Muslim/Abu Dawud) —
   ideal as a first expert match because the evaluator can check every
   citation against short, stable primary texts.

Already-debated motions (2, 4, 5, 6) should be avoided as openers in
expert mode unless rerun deliberately to test the expert personas against
the earlier generic-agent results.
