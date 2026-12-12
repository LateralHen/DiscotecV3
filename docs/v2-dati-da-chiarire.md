# Dati della V2 da chiarire con il negozio

Elenco di tutto quello che nei dati della V2 non è chiaro e va confermato prima (o durante) la migrazione alla V3.

- **Fonte**: database della V2 `C:\Discotec\Discotec.db`, tabella `Articoli` (163.412 righe), letto in sola lettura l'11/12/2026. Dove non è detto altro, i dati vengono da questa tabella.
- **Come usarlo**: per ogni punto c'è cosa abbiamo visto, qualche esempio, la nostra ipotesi e la domanda da fare. Scrivere la risposta in **Risposta del negozio**.
- Gli esempi riportano `Codice`, `Marca`, `Titolo` così come sono nel database (i codici a volte hanno perso gli zeri iniziali).

---

## 1. Campo "Cliente"

**Cosa vediamo**: compilato in circa 1.500 articoli, ma non contiene nomi di clienti: solo 33 sigle diverse. Le più usate: `DSG` (641), `*` (628), `dsg` (153), `VE` (18), `*/VE` (13), `DGS` (11).

| Codice | Marca | Titolo | Cliente | Esistenza |
| --- | --- | --- | --- | --- |
| 17685087528 | MUSIC & ARTS | MUSIC FOR THREE+EIGHT WHISKUS+FOUR | DSG | 1 |
| 196588276620 | SONY | CHANTE PIAF | * | 1 |
| 600753507681 | UNIVERSAL | HOT PARTY SPRING 2014 | VE | 2 |

**Ipotesi**: segni interni (articolo segnalato, da vendere, ecc.), non prenotazioni.

**Domanda**: cosa significano `DSG` (e `DGS`), `*` e `VE`? Servono ancora?

**Risposta del negozio**:

---

## 2. Campo "Collocazione"

**Cosa vediamo**: compilato quasi sempre (163.338 articoli), 422 valori diversi. I più usati: `B` 18.722, `S` 13.321, `M` 12.184, `C` 8.668, `OP` 8.303, `DVD` 7.557, `D`, `R`, `P`, `H`, `G`, `VAR`, `REC`, `ANT`, `LIE`, `COM`, `ITA`, `CAR`.

| Codice | Autore | Titolo | Genere | Collocazione |
| --- | --- | --- | --- | --- |
| 13491325422 | BACH | SUITE X ORCH N 1-4 | CLA | B |
| 60046232 | BUSONI | OPERA X PF | CLA | B |
| 17685061820 | BERLIOZ | BENVENUTO CELLINI | OP | OP |

**Ipotesi**: nella classica la lettera sembra l'iniziale del compositore (Bach, Busoni → B); per gli altri un reparto (OP = opera, LIE = lieder, ANT = antologie…). Emiliano ritiene che oggi non abbia un significato preciso.

**Domanda**: la collocazione corrisponde a come sono sistemati i dischi in negozio? Va tenuta, corretta o eliminata?

**Risposta del negozio**:

---

## 3. Campo "Scorta"

**Cosa vediamo**: compilato solo in 1.535 articoli, quasi sempre con `30` (925), `20` (326), `10` (201).

| Codice | Marca | Titolo | Esistenza | Scorta |
| --- | --- | --- | --- | --- |
| 22924545627 | ERATO | PARADISO E LA PERI OP 50 | 1 | 30 |
| 28941161826 | DECCA | OTELLO | 1 | 30 |

**Ipotesi**: non è una scorta minima reale (30 copie di un'opera completa non sono plausibili); forse un altro uso del campo.

**Domanda**: cosa indicano 10, 20, 30 in questo campo?

**Risposta del negozio**:

---

## 4. Campo "Distribuzione"

**Cosa vediamo**: 462 valori diversi. Molti sono distributori riconoscibili (POLYGRAM, DUCALE, SONY, EMI, CGD, JUPITER, EDEL, BERTONI, AUDIOGLOBE…). Altri no:

| Valore | Articoli | Esempio (Marca – Titolo) |
| --- | --- | --- |
| `FC` | 36.895 | INEDITA – POT POURRI OP 14/NOTTURNO OP 9 |
| `USATO` | 9.936 | MUSIC & ARTS – MUSIC FOR THREE… |
| `NC` | 8.430 | MUSIC & ARTS – SIGFRIDO METROPOLITAN 1937 |
| `MT` | 2.928 | DECCA VIRTUOSO – REQUIEM |
| `SELF` | 1.285 | LINN SACD – SON X VL OP 5 |
| `DISCOTECA` | 750 | OPUS 111 – TOCCATA BWV 913 |
| `…/CV` (es. `DUCALE/CV`, `CODAEX/CV`) | 5.275 in totale con "CV" | H M – COMPETIZIONE INTERNAZIONALE VAN CLIBURN |

**Ipotesi**: `USATO` = disco usato; `/CV` = conto vendita; `FC` = fuori catalogo?; `NC` = non classificato?; `DISCOTECA` = di proprietà del negozio?

**Domanda**: cosa significano `FC`, `NC`, `MT`, `SELF`, `DISCOTECA` e il suffisso `/CV`?

**Risposta del negozio**:

---

## 5. Campo "DataFC" (nella scheda: "Data disco")

**Cosa vediamo**: compilato in 18.281 articoli. Spesso un anno (`2010`, `2013`…), ma anche date (`20/02/09`), mesi (`11/2019`) e valori che non sono date: `BEL` (234), `CV` (150), `M` (119), `BELLI` (91), numeri come `606465` (90), `604548` (89).

| Codice | Marca | Titolo | DataFC |
| --- | --- | --- | --- |
| 25091000425 | WINTER & WINTER | ULRICHT/PRIMAL LIGHT | BEL |
| 17685125720 | MUSIC & ARTS | COMPLETE RECORDINGS 1914-25 | 606465 |

**Ipotesi**: "FC" potrebbe essere "fuori catalogo" e la data quella in cui è uscito di catalogo; `BEL`/`BELLI` e i numeri sembrano riferimenti di un fornitore o di una bolla.

**Domanda**: cosa rappresenta questo campo? Cosa sono `BEL`, `BELLI`, `CV`, `M` e i numeri a 6 cifre?

**Risposta del negozio**:

---

## 6. Campo "DataUscita"

**Cosa vediamo**: compilato in 12.497 articoli. Anni e date, ma anche `CV1` (1.872), `C 2008` (116), `C 2009` (91), `C/V` (80).

| Codice | Marca | Titolo | DataUscita | Distribuzione |
| --- | --- | --- | --- | --- |
| 93046721466 | H M SACD | THE CRIES OF LONDON | CV1 | DUCALE |
| 93046721824 | H M | COMPETIZIONE INTERNAZIONALE VAN CLIBURN | CV1 | DUCALE/CV |

**Ipotesi**: `CV1`, `C/V`, `C 2008` legati al conto vendita.

**Domanda**: cosa significano `CV1`, `C/V`, `C 2008`?

**Risposta del negozio**:

---

## 7. Campo "PrezzoListino" (nella V3: prezzo di acquisto)

**Cosa vediamo**:
- 13.580 articoli hanno un prezzo di acquisto tra 0,01 e 1,00 € (molti `0,50` e `0,30`), con prezzi di vendita normali.
- In 4.311 articoli il prezzo di acquisto è **più alto** del prezzo di vendita.

| Codice | Marca | Titolo | PrezzoListino | PrezzoVendita |
| --- | --- | --- | --- | --- |
| 17685023521 | MUSIC & ARTS | SINF N 9+KINDERTOTENLIEDER | 0,30 | 20,00 |
| 13491331126 | DELOS | PETERSBURG+6 ROMANZE | 1,00 | 19,50 |

**Ipotesi**: i valori molto bassi sono usati acquistati a lotto, oppure il campo è stato usato per altro.

**Domanda**: il "prezzo di listino" della V2 è davvero il prezzo di acquisto? Cosa significano i valori da 0,30 / 0,50?

**Risposta del negozio**:

---

## 8. Prezzi ancora in lire

**Cosa vediamo**: 3.374 articoli con prezzo di vendita sopra 1.000 (es. `20000`), con prezzo di listino tipo `7500`.

| Codice | Titolo | PrezzoVendita | PrezzoListino |
| --- | --- | --- | --- |
| 17685029620 | CONC X PF N 5 OP 58/CONC X PF N 2 | 20000 | 7500 |
| 17685031720 | BALLATE N 1-4+BERCEUSE OP 57+PRELUDI OP 28 | 20000 | 7500 |

**Già deciso**: non si convertono, si importano vuoti e si riprezzano quando serve.

**Domanda**: confermare che sono lire (prima del 2002).

**Risposta del negozio**:

---

## 9. Campo "Iva"

**Cosa vediamo**: quasi tutti `20` (133.124), `22` (23.629), `0` (5.193), `21` (1.421). Poi valori strani: `10` (20), `2` (13), `4` (6), `1` (2), `42` (1), `33` (1).

| Codice | Marca | Titolo | Iva |
| --- | --- | --- | --- |
| 5028421941035 | BRILLIANT | A BACH CHRISTMAS | 42 |
| 9790705024524 | FLORESTANO | BACH SUITE BWV 997 … + CD | 4 |
| 28948220168 | DGG GRAND OPERA | MESSA DA REQUIEM | 2 |

**Ipotesi**: `20` e `21` sono vecchie aliquote; `4` potrebbe essere l'IVA dei libri; `42`, `33`, `2`, `1` errori di battitura.

**Domanda**: in vendita oggi si usa sempre il 22%? Si possono portare tutti a 22% tranne libri (4%) e gli `0`?

**Risposta del negozio**:

---

## 10. Codici del campo "Genere"

**Cosa vediamo**: 65 valori diversi, anche duplicati in minuscolo (`pop`, `cla`). I più usati: `CLA` 73.562, `POP` 26.823, `OP` 12.578, `JAZ` 11.722, `ITA` 11.048, `DVD` 7.441, `REC` 4.486, `OST` 4.281, `ETN` 3.325, `LIE` 2.558, `JIT` 1.193, `CAR` 1.072, `BLU`, `LIB`, `BAL`, `ORC`, `BAM`, `NEW`, `NAT`, `MUS`, `GOS`, `BAN`, `POE`.

| Genere | Esempio di titolo |
| --- | --- |
| `JIT` | +AIRES TANGO 30 |
| `CAR` | 5 LEGGENDE LE |
| `BAM` | 100 BEST CHILDREN CLASSICS |
| `ORC` | 007 CLASSICS |
| `BAN` | 32 INNI NAZIONALI MONDIALI DI CALCIO 2006 |

**Ipotesi**: CLA classica, OP opera, JAZ jazz, ITA italiana, REC recital, OST colonne sonore, ETN etnica, LIE lieder, BLU blues, LIB libri, BAL balletto, BAM bambini, NAT Natale, MUS musical, GOS gospel, POE poesia. Non chiari: `JIT`, `CAR`, `ORC`, `BAN`, `NEW`.

**Domanda**: confermare l'elenco e il significato di `JIT`, `CAR`, `ORC`, `BAN`, `NEW`. Il genere `DVD` è un genere o un formato?

**Risposta del negozio**:

---

## 11. Codici del campo "Tipo" (formato)

**Cosa vediamo**: 44 valori diversi. Chiari: `CD` (136.258), `DVD` (14.501), `LP` (5.183). Da chiarire: `SAC` (3.141), `CDS` (1.721), `CDV` (1.572), `LIB` (662), `B/R` (172), `CD+` (44), `BR` (24), `LP4` (8), `DC` (7), e varianti scritte male (`cd`, `òP`, `LP'`).

| Codice | Marca | Titolo | Tipo |
| --- | --- | --- | --- |
| 13491323763 | DELOS SACD | SINF N 2 | SAC |
| 855317003882 | ODRADEX | NUIT DE MAI = recital x sax | CDS |
| 888837322621 | SONY | CONC X PF N 3 … +DVD | CDV |
| 44007344774 | DGG | MANON berlino 2007 | B/R |

**Ipotesi**: `SAC` SACD, `CDV` CD + DVD, `B/R` e `BR` Blu-ray, `LIB` libro, `CDS` CD singolo?, `LP4` cofanetto di 4 LP?

**Domanda**: confermare, e dire cosa sono `CDS`, `CD+`, `DC`.

**Risposta del negozio**:

---

## 12. Codici molto corti

**Cosa vediamo**: 779 articoli hanno un codice di meno di 8 cifre, quindi non sono barcode EAN.

| Codice | Titolo |
| --- | --- |
| 4808 | MUSICA BAROCCA PERUVIANA |
| 13086 | MUSICA X PF |
| 3070307 | DE DIVINA PROPORTIONE … |

**Ipotesi**: codici interni assegnati a mano a dischi senza barcode.

**Domanda**: è così? Questi dischi hanno un'etichetta con quel codice? (Nella V3 i dischi senza barcode avranno un codice interno che inizia con `20`.)

**Risposta del negozio**:

---

## 13. Titoli con la lista dei brani

**Cosa vediamo**: 24.863 titoli contengono `=` seguito dai brani, spesso in minuscolo.

| Codice | Titolo |
| --- | --- |
| 75678981982 | THE PAPER TRAIL=i m illy+ready for whatever+on top of the world+… |
| 93046722425 | 1000 A MASS FOR THE END OF TIME = canto medioevale e polifonia per l ascensione |

**Ipotesi**: prima dell'`=` il titolo, dopo il contenuto o una descrizione.

**Domanda**: è una convenzione voluta? Nella V3 conviene separare titolo e contenuto.

**Risposta del negozio**:

---

## 14. Esistenza negativa

**Cosa vediamo**: 2 articoli con esistenza `-1`.

| Codice | Marca | Titolo | Esistenza |
| --- | --- | --- | --- |
| 8007194200676 | TACTUS | SON X VL SOLO COL BASSO OP 1 N 1-12 | -1 |
| 761203563821 | CPO | GRANDE SON X VCL E PF OP 11… | -1 |

**Domanda**: portarli a 0?

**Risposta del negozio**:

---

## 15. Tabella "Venduti"

**Dove**: tabella `Venduti` dello stesso database (29.640 righe, colonne `Codice` e `Quantita`, nessuna data).

**Cosa vediamo**: quantità da -11 a 39, di cui 240 negative; 1.038 righe hanno un codice che non esiste più tra gli articoli.

| Codice | Quantita |
| --- | --- |
| 147 | -3 |
| 1007 | 4 |

**Già deciso**: non si migra; si esporta in un CSV a parte.

**Domanda**: a cosa serviva (contatore per *Stampa → Venduti* e *Azzera venduti*)? Lo guardate ancora?

**Risposta del negozio**:
