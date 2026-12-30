package main

// Per-language gloss engines.
//
// Elevated gloss is one surface syntax, but it is not one language:
// ID-gloss labels are drawn from a spoken language (English for BSL,
// Dutch for NGT, Portuguese for LGP/Libras...), mouthing follows that
// language, fingerspelling is two-handed in BSL and one-handed in
// ASL/NGT/LSFB/LGP/Libras, loan-sign and fingerspelling notation
// conventions differ, and scope (non-manual) semantics are
// per-language grammar. An engine codifies exactly those choices so
// they are data -- inspectable, overridable by a JSON pack, and
// testable -- instead of constants smeared through the parser.
//
// Honesty rule, same as the lexicon: an engine records what is
// checked and marks the rest. Built-in scope semantics are schematic
// defaults shared across engines, Status "schematic-unvalidated";
// they are placeholders for signer/researcher codification per
// language, not claims about BSL/NGT/ASL grammar. Structural facts
// that do differ (codes, gloss/mouthing language, fingerspelling
// handedness and charset, notation conventions) are codified per
// engine with sources. No lexical forms live here.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"unicode"
)

// signScopeSemantics is what a bracketed scope does to the pose.
// Nod/Shake are amplitudes animated over the scope span; the rest
// are held values. Zero means "leave the lexicon pose alone".
type signScopeSemantics struct {
	Brow      string  `json:"brow,omitempty"`    // raise|furrow
	Eyelids   string  `json:"eyelids,omitempty"` // wide|narrow|closed
	Mouth     string  `json:"mouth,omitempty"`   // open|round|teeth|flat|closed
	HeadPitch float64 `json:"head_pitch,omitempty"`
	HeadTilt  float64 `json:"head_tilt,omitempty"`
	Nod       float64 `json:"nod,omitempty"`   // one nod over the span
	Shake     float64 `json:"shake,omitempty"` // headshake amplitude
}

// signLanguageEngine codifies one sign language's gloss conventions.
type signLanguageEngine struct {
	Code    string   `json:"code"` // ISO 639-3 (bfi, ase, dse, psr, bzs, sfb) or und/demo
	Aliases []string `json:"aliases,omitempty"`
	Acronym string   `json:"acronym"` // BSL, ASL, NGT, LGP, Libras, LSFB
	Name    string   `json:"name"`
	Endonym string   `json:"endonym,omitempty"`
	// GlossLanguage is the spoken language ID-gloss labels are drawn
	// from; Mouthing lists expected mouthing languages ([mouth:pt]).
	GlossLanguage string   `json:"gloss_language"`
	Mouthing      []string `json:"mouthing,omitempty"`
	// Fingerspelling: handedness is the big structural split
	// (BSL two-handed, the others here one-handed). Charset is the
	// letters FS-... may contain; Rate is seconds per letter.
	FingerspellingHands   int     `json:"fingerspelling_hands,omitempty"` // 0 unknown | 1 | 2
	FingerspellingCharset string  `json:"fingerspelling_charset,omitempty"`
	FingerspellingRate    float64 `json:"fingerspelling_rate,omitempty"`
	// ManualAlphabet is the engine's letter forms as data: letter ->
	// per-finger spec + orientation + motion (signhand.go). It is a
	// slot every engine has; only engines whose alphabet has been
	// codified fill it. An empty slot means FS- tokens cannot
	// render letter forms for that language -- BSL's two-handed
	// alphabet in particular is a different mechanism (non-dominant
	// hand as base, vowels on its fingertips) and is NOT faked by
	// filling this slot with one-handed shapes.
	ManualAlphabet map[string]signLetter `json:"manual_alphabet,omitempty"`
	// NameSignConvention declares, per language, how name signs are
	// represented. It is empty in the core and in most packs: the
	// core format only guarantees the handshape annotation mechanism
	// (^hs:, lexicon handshape field). ASL sets it because in ASL a
	// name sign standardly IS a (gloss, handshape) pair -- an ASL
	// particularity, declared here, not a core default other
	// engines inherit.
	NameSignConvention string `json:"name_sign_convention,omitempty"`
	// Notation conventions: FS- prefix everywhere here; ASL writes
	// loan signs #BACK, NGT corpus notation writes fingerspelling
	// #a-b. ClassifierPrefix and PointingGloss name the spatial
	// grammar tokens (CL:..., IX(a)).
	FingerspellingPrefix    string `json:"fingerspelling_prefix,omitempty"`
	FingerspellingAltPrefix string `json:"fingerspelling_alt_prefix,omitempty"`
	LoanPrefix              string `json:"loan_prefix,omitempty"`
	ClassifierPrefix        string `json:"classifier_prefix,omitempty"`
	PointingGloss           string `json:"pointing_gloss,omitempty"`
	// GlossAliases maps notation variants to canonical glosses
	// (INDEX -> IX). Never translations: an alias must be the same
	// sign type under another label convention, not another language's
	// word for it.
	GlossAliases map[string]string `json:"gloss_aliases,omitempty"`
	// PointingShorthands maps a written person gloss to a reserved
	// person locus (NGT IK -> 1, JIJ -> 2): shorthand for pointing
	// at that locus, not a separate lemma. The written gloss is kept
	// -- it carries person context bare pointing drops -- while the
	// locus drives agreement and the form resolves to the pointing
	// gloss's lexicon entry.
	PointingShorthands map[string]string             `json:"pointing_shorthands,omitempty"`
	Markers            []string                      `json:"markers,omitempty"`
	Scopes             map[string]signScopeSemantics `json:"scopes,omitempty"`
	Status             string                        `json:"status"` // schematic-unvalidated | signer-validated
	Sources            []string                      `json:"sources,omitempty"`
	Notes              []string                      `json:"notes,omitempty"`
}

var signDefaultMarkers = []string{"arc", "circle", "straight", "fast", "slow", "big", "small", "toward", "away"}

// signDefaultScopes are the schematic scope defaults. They are the
// starting point every built-in engine inherits and a language pack
// overrides; Status stays schematic-unvalidated until a signer or
// grammar source codifies them per language.
func signDefaultScopes() map[string]signScopeSemantics {
	return map[string]signScopeSemantics{
		"?":     {Brow: "raise", Eyelids: "wide", HeadPitch: 4},
		"wh":    {Brow: "furrow", HeadPitch: 6},
		"topic": {Brow: "raise", Nod: 3},
		"neg":   {Brow: "furrow", Shake: 14},
		"cond":  {Brow: "raise", HeadTilt: 6},
		"rs":    {HeadTilt: 7}, // + yaw/gaze toward the locus, dynamic
		"mouth": {Mouth: "open"},
	}
}

func genericSignEngine() signLanguageEngine {
	return signLanguageEngine{
		Code: "und", Acronym: "UND", Name: "Undetermined / generic elevated gloss",
		GlossLanguage: "en", Mouthing: []string{"en"},
		FingerspellingPrefix: "FS-", FingerspellingCharset: "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
		FingerspellingRate: 0.28, ClassifierPrefix: "CL:", PointingGloss: "IX",
		GlossAliases: map[string]string{"INDEX": "IX", "POINT": "IX"},
		Markers:      append([]string(nil), signDefaultMarkers...),
		Scopes:       signDefaultScopes(),
		Status:       "schematic-unvalidated",
		Notes:        []string{"Generic engine: shared surface syntax only, no language claimed."},
	}
}

// mkAdapt is mk plus per-language adaptation: the writing-system
// core (surface syntax, marker inventory, validation) stays the
// same for every language; what a pack adapts is exactly the local
// layer -- scope semantics, gloss aliases, the pointing gloss, the
// manual alphabet. LPSL and Signuno below are the worked proof:
// same core, visibly different local choices.
func mkAdapt(e signLanguageEngine, scopeOverrides map[string]signScopeSemantics, aliases map[string]string, pointing string) signLanguageEngine {
	g := genericSignEngine()
	e.Markers = g.Markers
	e.Scopes = g.Scopes
	for k, v := range scopeOverrides {
		e.Scopes[k] = v
	}
	e.GlossAliases = g.GlossAliases
	for k, v := range aliases {
		e.GlossAliases[k] = v
	}
	e.FingerspellingPrefix = g.FingerspellingPrefix
	e.FingerspellingRate = g.FingerspellingRate
	e.ClassifierPrefix = g.ClassifierPrefix
	e.PointingGloss = g.PointingGloss
	if pointing != "" {
		e.PointingGloss = pointing
	}
	e.Status = "schematic-unvalidated"
	return e
}

// builtinSignEngines is the codified registry. Order is the study
// order: BSL first (intended tester's strongest), LSFB second, then
// the languages Joop wants to learn (NGT, ASL, LGP, Libras).
func builtinSignEngines() []signLanguageEngine {
	mk := func(e signLanguageEngine) signLanguageEngine {
		g := genericSignEngine()
		e.Markers = g.Markers
		e.Scopes = g.Scopes
		e.GlossAliases = g.GlossAliases
		e.FingerspellingPrefix = g.FingerspellingPrefix
		e.FingerspellingRate = g.FingerspellingRate
		e.ClassifierPrefix = g.ClassifierPrefix
		e.PointingGloss = g.PointingGloss
		e.Status = "schematic-unvalidated"
		return e
	}
	return []signLanguageEngine{
		mk(signLanguageEngine{
			Code: "bfi", Aliases: []string{"bsl"}, Acronym: "BSL",
			Name: "British Sign Language", Endonym: "British Sign Language",
			GlossLanguage: "en", Mouthing: []string{"en"},
			FingerspellingHands: 2, FingerspellingCharset: "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
			Sources: []string{
				"BSL SignBank (UCL DCAL) https://bslsignbank.ucl.ac.uk/about/dictionary/ -- ID-glosses/variants; non-commercial, no bulk redistribution",
				"BSL Corpus Project https://bslcorpusproject.org/projects/",
				"Sutton-Spence & Woll, The Linguistics of British Sign Language (1999)",
				"Digging into Signs gloss annotation standard (BSL/NGT, 2015)",
			},
			Notes: []string{
				"Two-handed fingerspelling: non-dominant hand is the base, vowels touch its fingertips. FS- tokens therefore reject lh:/rh: one-hand control.",
				"ID-gloss labels in English; mouthing English. Scope semantics schematic until signer-codified.",
			},
		}),
		mk(signLanguageEngine{
			Code: "sfb", Aliases: []string{"lsfb"}, Acronym: "LSFB",
			Name: "French Belgian Sign Language", Endonym: "Langue des signes de Belgique francophone",
			GlossLanguage: "fr", Mouthing: []string{"fr"},
			FingerspellingHands: 1, FingerspellingCharset: "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
			Sources: []string{
				"Corpus LSFB / Lex-LSFB (UNamur), CC BY-NC-SA 4.0",
				"Meurant, Le regard en langue des signes (2008) -- anaphora/loci/gaze",
				"LSFB asbl, Grammaire de LSFB (2014)",
			},
			Notes: []string{
				"Spelling LSFB, not LSBF. One-handed fingerspelling, French-family alphabet.",
				"ID-gloss labels and mouthing in French: gloss labels are not English translations of BSL labels.",
			},
		}),
		mk(signLanguageEngine{
			Code: "dse", Aliases: []string{"ngt"}, Acronym: "NGT",
			Name: "Dutch Sign Language", Endonym: "Nederlandse Gebarentaal",
			GlossLanguage: "nl", Mouthing: []string{"nl"},
			FingerspellingHands: 1, FingerspellingCharset: "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
			FingerspellingAltPrefix: "#",
			ManualAlphabet:          ngtManualAlphabet(),
			PointingShorthands:      map[string]string{"IK": "1", "JIJ": "2"},
			Sources: []string{
				"NGT SignBank (Radboud CLS) https://signbank.cls.ru.nl/ -- Dutch ID-gloss + English annotation gloss",
				"Corpus NGT; Digging into Signs gloss annotation standard (BSL/NGT, 2015)",
				"SIGN-HUB notational conventions: #a-b fingerspelled letters",
			},
			Notes: []string{
				"One-handed fingerspelling (French tradition). Corpus notation #a-b is accepted as fingerspelling alongside FS-AB.",
				"ID-gloss labels in Dutch (SignBank also carries an English annotation gloss; the Dutch label is canonical here).",
				"Person reference is pointing (Signbank lemma PT: chest point = ik/mij/mijn, variable-direction point = jij/hij/zij/...; no separate IK/JIJ lemmas, learner check 2026-12-22). Written IK/JIJ are SignScore shorthand for pointing at the reserved first/second-person loci 1/2 -- person context the bare point drops, kept in the written form, not claimed as Signbank lemmas.",
				"Manual alphabet: 24 documented letters codified from the #A-#Z entries (signscore lexicon/ngt.json, Global Signbank tables CC BY 4.0) + 2 borrowed fallbacks = 26/26 codified. #L is not public and #R does not exist in the dataset, so L/R use the common French-tradition/ASL shapes (L index up + thumb out, R index+middle crossed), marked fallback in the data; using them warns and they are not documented NGT until evidence confirms. Letter specs are the schematic class-label approximation (see ngtManualAlphabet), not signer-validated forms; #H up vs #N down is the one observed orientation contrast.",
			},
		}),
		mk(signLanguageEngine{
			Code: "ase", Aliases: []string{"asl"}, Acronym: "ASL",
			Name: "American Sign Language", Endonym: "American Sign Language",
			GlossLanguage: "en", Mouthing: []string{"en"},
			FingerspellingHands: 1, FingerspellingCharset: "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
			LoanPrefix:         "#",
			ManualAlphabet:     aslManualAlphabet(),
			NameSignConvention: "gloss+handshape",
			Sources: []string{
				"Manual alphabet: ASL one-handed vs BSL two-handed (see examples/sign-sources.json)",
				"ASL gloss conventions: IX pointing, CL: classifiers, FS- fingerspelling, # loan signs",
				"ASL manual alphabet letter handshapes: the standard taught one-handed alphabet, recorded in signhand.go as schematic per-finger specs (A/S/T = one fist, three thumb placements; U/V = spread; M/N = thumb under two vs three fingers; J/Z = shape + motion)",
				"Name signs in ASL: an arbitrary name sign is standardly built on a handshape (often an initial) at a location -- the (gloss, handshape) pairing this pack declares; descriptive name signs exist too and are not reducible to it",
			},
			Notes: []string{
				"One-handed fingerspelling; lexicalised fingerspelling is common, so FS- duration/rate matters.",
				"#BACK is a loan sign (lexicalised fingerspelling), parsed as gloss LOAN-BACK, distinct from FS-BACK.",
				"Manual alphabet codified as data (manual_alphabet): FS- renders letter by letter from these specs. Specs are schematic and unvalidated, like everything in this engine.",
				"NAME-SIGN CONVENTION (ASL-specific, declared by this pack only): a name-sign lexicon entry is a (gloss, handshape) pair by default -- the entry's handshape field (or a ^hs: annotation in the line) is REQUIRED-capable and its absence warns. The core format does not impose this on any other language.",
			},
		}),
		mk(signLanguageEngine{
			Code: "psr", Aliases: []string{"lgp"}, Acronym: "LGP",
			Name: "Portuguese Sign Language", Endonym: "Língua Gestual Portuguesa",
			GlossLanguage: "pt", Mouthing: []string{"pt"},
			FingerspellingHands: 1, FingerspellingCharset: "ABCDEFGHIJKLMNOPQRSTUVWXYZÇÁÀÂÃÉÊÍÓÔÕÚ",
			Sources: []string{
				"LGP manual alphabet: one-handed, 26 letters + ç and accented vowels with added movement; Swedish-origin, distinct from Libras",
				"Constitutional recognition 1997 (art. 74)",
			},
			Notes: []string{
				"One-handed datilologia; FS- charset includes Ç and accented vowels (movement distinguishes them, schematic rig cannot show it yet).",
				"Gloss labels/mouthing Portuguese. Not Libras: different language, different alphabet history.",
			},
		}),
		mk(signLanguageEngine{
			Code: "bzs", Aliases: []string{"libras"}, Acronym: "Libras",
			Name: "Brazilian Sign Language", Endonym: "Língua Brasileira de Sinais",
			GlossLanguage: "pt", Mouthing: []string{"pt"},
			FingerspellingHands: 1, FingerspellingCharset: "ABCDEFGHIJKLMNOPQRSTUVWXYZÇÁÀÂÃÉÊÍÓÔÕÚ",
			Sources: []string{
				"Libras manual alphabet (datilologia): unimannual, 26 letters + Ç, some letters distinguished by movement",
				"Glosa conventions: Portuguese ID-gloss labels, hyphenated compounds (ENTENDER-NÃO)",
			},
			Notes: []string{
				"One-handed datilologia; gloss labels may carry Portuguese diacritics (NÃO), so the gloss charset is Unicode uppercase, not ASCII.",
				"Gloss labels/mouthing Portuguese. Not LGP: same gloss language, different sign language and lexicon.",
			},
		}),
		mk(signLanguageEngine{
			Code: "swl", Aliases: []string{"sts"}, Acronym: "STS",
			Name: "Swedish Sign Language", Endonym: "Svenskt teckenspråk",
			GlossLanguage: "sv", Mouthing: []string{"sv"},
			FingerspellingHands: 1, FingerspellingCharset: "ABCDEFGHIJKLMNOPQRSTUVWXYZÅÄÖ",
			Sources: []string{
				"Svenskt teckenspråkslexikon (Stockholm University) https://teckensprakslexikon.su.se/ -- 21,690 published signs checked 2026-12-30; browsable dictionary with form descriptions/transcription, no bulk download or API offered and no licence stated on the dictionary site itself: link/annotate only, ask before import",
				"SL Data Compendium entry for the Swedish Sign Language Dictionary https://www.sign-lang.uni-hamburg.de/lr/compendium/lex/ssld.html -- lists CC BY-NC-SA 4.0 and public browsable access (secondary claim, not confirmed at source 2026-12-30)",
				"Swedish manual alphabet (handalfabetet): one-handed, Swedish letters incl. Å Ä Ö; letter forms not codified in this pack yet",
			},
			Notes: []string{
				"Engine shell only: the STS lexicon is deliberately empty until Stockholm University confirms licence + bulk/API access (ask drafted in signscore languages/sts.md, not sent). No STS forms are invented or scraped per-page at scale.",
				"ID-gloss labels in Swedish; mouthing Swedish. Scope semantics schematic until signer-codified.",
				"One-handed fingerspelling charset includes ÅÄÖ; manual-alphabet letter specs are an empty slot (STS letter handshapes differ from ASL: e.g. D/G/H/S correspond to ASL B/S/F/C shapes), so FS- renders only with a lexicon FS entry until codified from a checked source.",
			},
		}),
		mk(signLanguageEngine{
			Code: "gsg", Aliases: []string{"dgs"}, Acronym: "DGS",
			Name: "German Sign Language", Endonym: "Deutsche Gebärdensprache",
			GlossLanguage: "de", Mouthing: []string{"de"},
			FingerspellingHands: 1, FingerspellingCharset: "ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÜ",
			Sources: []string{
				"SignDict https://signdict.org -- crowdsourced DGS dictionary, official GraphQL API https://signdict.org/graphql-api (docs github.com/signdict/website/wiki/API); per-video CC licences vary (mostly CC BY-NC-SA 3.0 DE, some BY-SA 3.0 DE / BY-NC-SA 4.0 / BY 4.0), recorded per entry; API terms: display the video licence, do not hotlink the CDN -- SignScore links entry pages, never copies/hotlinks videos",
				"SignDict code MPL-2.0 (github.com/signdict/website), Prototype Fund/BMBF funded; crowdsourced, hearing-led origin (CODA founder), anyone can add via webcam -- quality varies, entries confidence low, not signer-validated",
				"DGS manual alphabet: one-handed, German letters incl. Ä Ö Ü; letter forms not codified in this pack yet (empty slot)",
			},
			Notes: []string{
				"Video-link documentation only: SignDict has no phonology fields (word -> video), so every DGS entry renders as a neutral flagged placeholder pose; the linked video is the form. No DGS form is invented from the German word.",
				"ID-gloss labels are German words uppercase (HALLO, WASSER, KÖNNEN); mouthing German. Scope semantics schematic until signer-codified.",
				"Manual-alphabet letter specs are an empty slot, so FS- renders only with a lexicon FS entry until codified from a checked source.",
			},
		}),
		// Constructed systems, added 2026-12-17 as the fully-worked
		// exemplar packs: their creators document them in the open,
		// so the whole documented system can be codified and tested
		// without inventing natural-language forms. They are also the
		// contrast case: same writing-system core, different local
		// adaptation (pointing gloss, scopes, alphabet).
		mkAdapt(signLanguageEngine{
			Code: "lpsl", Aliases: []string{"luka-pona", "lukapona"}, Acronym: "LPSL",
			Name: "Luka Pona Sign Language", Endonym: "luka pona",
			GlossLanguage: "tok", Mouthing: []string{},
			FingerspellingHands: 1, FingerspellingCharset: "AEIJKLMNOPSTUW",
			Sources: []string{
				"sona pona wiki, Dictionary of luka pona https://sona.pona.la/wiki/Dictionary_of_luka_pona -- per-sign handshape/location/movement/etymology + video per sign; wiki text CC BY-SA 3.0 or later (sona pona:Copyrights), media may differ per file",
				"sona pona wiki, luka pona https://sona.pona.la/wiki/luka_pona -- grammar: SOV, NI indexing, postpositions/postverbs, negation and question nonmanuals, 14-letter manual alphabet (one- and two-handed variants)",
				"luka pona hub (jan Lakuse, jan Tepo) https://luka.pona.la/about.en.html -- LPSL is communally constructed, initiated by jan Olipija (HH BSL user); not a substitute for natural sign languages",
				"Predecessors disambiguated: toki pona luka (Signed Toki Pona, Sonja Lang, Toki Pona: The Language of Good 2014) is a manually coded relex of Toki Pona, SVO/TP grammar; Chuff's TPSL (2013) is an earlier separate project. luka pona (2020) is neither: own SOV grammar, own signs",
			},
			Notes: []string{
				"Gloss labels are the Toki Pona words themselves, uppercase (SOWELI, PAN, MOKU). No li/e signs exist; basic order is subject NI-1 object NI-2 verb, NI omitted after pointing-type subjects (MI, SINA, ONA, IJO).",
				"Pointing gloss is NI (this/that/index), not IX: NI(a) binds a locus here, and NI-1/NI-2 in community gloss are locus suffixes -- the pack writes them NI(a)/NI(b).",
				"Nine handshapes only (wan, tu, tawa, kiwen, supa, nena, sike, telo, lili) -- an accessibility feature of the system; the schematic rig maps them onto its shape categories and says so per entry.",
				"Manual alphabet: 14 letters (a e i j k l m n o p s t u w), documented in one-handed (French-family) and two-handed (BANZSL) variants; engine codifies the one-handed variant, hands=1. Words without signs are fingerspelled.",
				"Yes/no questions are NOT brow-raise here: documented marking is a confused expression / head tilted to the side, so this pack overrides the shared [? scope (brow furrow + head tilt). Wh-questions end in SEME. Negation is ALA or headshake + furrowed brows + frown, matching the shared [neg scope.",
			},
		}, map[string]signScopeSemantics{
			"?": {Brow: "furrow", HeadTilt: 8},
		}, map[string]string{"INDEX": "NI"}, "NI"),
		mkAdapt(signLanguageEngine{
			Code: "sgnu", Aliases: []string{"signuno"}, Acronym: "Signuno",
			Name: "Signuno (manually coded Esperanto)", Endonym: "Signuno",
			GlossLanguage: "eo", Mouthing: []string{"eo"},
			FingerspellingHands: 1, FingerspellingCharset: "ABCĈDEFGĜHĤIJĴKLMNOPRSŜTUŬVZ",
			Sources: []string{
				"D-ro Signuno (anonymous), Signuno: Signolingvo por Esperanto (2016) https://archive.org/stream/signuno/signuno_djvu.txt -- the primary book: 52 handshapes, 64 locations (00-63), basic/superior signs, ending movements. No licence stated at the source: link and cite, do not bulk-copy",
				"reta-lernejo/relo-signuno learning pages (GPL-2.0) https://reta-lernejo.github.io/relo-signuno/sintezo.html -- synthesisable basic dictionary (root = handshape letter + location + movement), 64 location descriptions; complete root lexicon imported into signscore lexicon/signuno.json under GPL-2.0 carve-out (3,211 roots, documented-from-GPL-source, 0 validated); handshape letters rig-codified only for b/C, others generic + flagged",
				"Esperanto manual alphabet (Wikipedia, citing Signuno 2023) -- letters static, upright, straight wrist, palm outward, no motion (an accessibility choice); digits one-handed; diacritic letters ĈĜĤĴŜŬ have own/derived signs",
				"Status: presented to the Deaf community 2010-12-15; a code for Esperanto, not a natural sign language -- roots follow Gestuno/International Sign, grammar follows Esperanto",
			},
			Notes: []string{
				"Signuno is a manually coded form of Esperanto, not a sign language of its own: one Esperanto root = one handshape (52, written a-z A-Z) at one of 64 numbered locations, and the grammatical ending is a movement added to the final root's hand. Gloss labels here are therefore Esperanto words (MI, LERNAS, LINGVON), and the lexicon entry's full_form carries the code (e.g. lingv = l@00, -on = $).",
				"Manual alphabet letters involve NO motion and are signed upright with a straight wrist, palm outward -- the opposite convention from most natural alphabets, codified here so a synthesiser does not import ASL habits.",
				"Pointing gloss IX is a SignScore writing-system convention in this pack, not a Signuno sign: Signuno pronouns are ordinary roots (mi/vi/li...). Loci/agreement machinery is available but Esperanto grammar rarely needs it.",
				"Scope semantics are Esperanto-shaped and schematic: questions are marked by the root ĈU or intonation in Esperanto, so [? is a writing-system scope for the nonmanual a signer adds, not a documented Signuno nonmanual. Marked schematic-unvalidated like every pack.",
			},
		}, nil, nil, ""),
		mkAdapt(signLanguageEngine{
			Code: "ils", Aliases: []string{"international-sign", "is"}, Acronym: "IS",
			Name: "International Sign", Endonym: "International Sign",
			GlossLanguage: "en", Mouthing: []string{},
			FingerspellingHands: 1, FingerspellingCharset: "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
			Sources: []string{
				"International Sign, ISO 639-3 ils (Wikidata Q35754): a pidgin-like international contact signing used at Deaf international events, with roots in Gestuno (1970s WFD); no single standardised lexicon or manual alphabet",
				"STIL summary report, International Sign translation (archive.org item STIL-summary-report-IS-translation; creators Razaq Fakir and Laura Lesmana W.) -- CC BY-NC-ND 4.0: annotate in place, do not redistribute derivatives",
				"Joop's archive.org ILS model-video downloads (on his device, identifiers pending) -- registered as candidate in signscore data/collections.json, licence per item to be checked at source before any use",
			},
			Notes: []string{
				"International Sign is a contact variety, not a codified language: gloss conventions vary by signer and event. This pack exists so IS material can be registered and annotated without pretending a standard exists; every scope semantic stays schematic-unvalidated.",
				"No standardised manual alphabet: fingerspelling follows the signer's own language (often one-handed ASL-style internationally). The codified one-handed A-Z is a pragmatic default, flagged as such.",
				"Pointing gloss IX follows the shared writing-system convention; IS lexicon entries may only enter with per-item provenance (video + licence), never from this pack's defaults.",
			},
		}, nil, nil, ""),
	}
}

// signEngineFor resolves a language tag (ISO code or alias, any case)
// to its engine. "und"/"demo"/"" get the generic engine; anything
// else unknown is an error naming the registry, because silently
// glossing an uncodified language with another language's conventions
// is exactly the failure this layer exists to prevent. A JSON pack
// (--engine) is how a new language gets codified.
func signEngineFor(tag string) (signLanguageEngine, error) {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "" || tag == "und" || tag == "demo" {
		e := genericSignEngine()
		if tag == "demo" {
			e.Code, e.Acronym = "demo", "DEMO"
		}
		return e, nil
	}
	for _, e := range builtinSignEngines() {
		if e.Code == tag {
			return e, nil
		}
		for _, a := range e.Aliases {
			if a == tag {
				return e, nil
			}
		}
	}
	var known []string
	for _, e := range builtinSignEngines() {
		known = append(known, e.Code+" ("+strings.Join(e.Aliases, ",")+")")
	}
	return signLanguageEngine{}, fmt.Errorf("unknown sign language %q: codified engines are %s; add one with --engine=pack.json", tag, strings.Join(known, ", "))
}

// canonicalSignLanguage maps a tag to its ISO code for comparison
// (bsl == bfi), leaving unknown tags lowercased as-is.
func canonicalSignLanguage(tag string) string {
	if e, err := signEngineFor(tag); err == nil {
		return e.Code
	}
	return strings.ToLower(strings.TrimSpace(tag))
}

func (e signLanguageEngine) validMarker(mk string) bool {
	for _, m := range e.Markers {
		if m == mk {
			return true
		}
	}
	return false
}

// validScope reports whether a bracket scope is codified for this
// language: a named scope from the semantics table, rs:<locus>, or
// mouth:<lang>. Mouthing in an unexpected language is a warning at
// parse time, not an error -- contact mouthing happens.
func (e signLanguageEngine) validScope(scope string) bool {
	if _, ok := e.Scopes[scope]; ok {
		return true
	}
	if strings.HasPrefix(scope, "rs:") && validLocus(scope[3:]) && scope[3:] != "" {
		return true
	}
	if strings.HasPrefix(scope, "mouth:") && len(scope) > 6 {
		return true
	}
	return false
}

func (e signLanguageEngine) mouthingExpected(lang string) bool {
	for _, m := range e.Mouthing {
		if m == lang {
			return true
		}
	}
	return len(e.Mouthing) == 0
}

// canonicalGloss applies notation aliases (INDEX -> IX). It never
// translates: gloss labels stay in the engine's gloss language.
func (e signLanguageEngine) canonicalGloss(gloss string) string {
	if c, ok := e.GlossAliases[gloss]; ok {
		return c
	}
	return gloss
}

// lexiconGloss is the lexicon entry a token's form comes from: a
// pointing shorthand (IK/JIJ) resolves to the pointing gloss entry,
// everything else is its own gloss.
func (e signLanguageEngine) lexiconGloss(tok signToken) string {
	if _, ok := e.PointingShorthands[tok.Gloss]; ok {
		return e.PointingGloss
	}
	return tok.Gloss
}

// entryFor resolves a token's lexicon entry. A pointing shorthand
// with its own entry wins over the pointing gloss entry: NGT IK is
// documented as a B-hand chest point (PT-Bhand:1) and JIJ as a
// 1-hand variable point (PT-1hand), which one shared IX entry
// cannot both be. Lexica without shorthand entries fall back to
// lexiconGloss, so IK/JIJ still render wherever IX does.
func (e signLanguageEngine) entryFor(lex signLexicon, tok signToken) (signEntry, bool) {
	if _, shorthand := e.PointingShorthands[tok.Gloss]; shorthand {
		if entry, ok := lex.Entries[tok.Gloss]; ok {
			return entry, true
		}
	}
	entry, ok := lex.Entries[e.lexiconGloss(tok)]
	return entry, ok
}

// validateFingerspelling checks FS- letters against the engine
// charset, so FS-Ç is LGP/Libras and an error in ASL, not a guess.
func (e signLanguageEngine) validateFingerspelling(letters string) error {
	if letters == "" {
		return fmt.Errorf("empty fingerspelling")
	}
	for _, r := range letters {
		if !strings.ContainsRune(e.FingerspellingCharset, unicode.ToUpper(r)) {
			return fmt.Errorf("fingerspelled letter %q not in %s charset %s", r, e.Acronym, e.FingerspellingCharset)
		}
	}
	return nil
}

// applyScopes layers the engine's codified scope semantics over a
// pose. phase is progress through the current gloss (0..1).
func (e signLanguageEngine) applyScopes(p signPose, scopes []string, phase float64) signPose {
	for _, s := range scopes {
		key := s
		if strings.HasPrefix(s, "rs:") {
			key = "rs"
		}
		if strings.HasPrefix(s, "mouth:") {
			key = "mouth"
		}
		sem, ok := e.Scopes[key]
		if !ok {
			continue
		}
		if sem.Brow != "" {
			p.Brow = sem.Brow
		}
		if sem.Eyelids != "" {
			p.Eyelids = sem.Eyelids
		}
		if sem.Mouth != "" {
			p.Mouth = sem.Mouth
		}
		p.HeadPitch += sem.HeadPitch
		p.HeadTilt += sem.HeadTilt
		p.HeadPitch += sem.Nod * math.Sin(phase*math.Pi)
		p.HeadYaw += sem.Shake * math.Sin(phase*2*math.Pi)
		if key == "rs" {
			// Role shift turns toward the locus being embodied.
			p.HeadYaw += 10
			p.Gaze = "left"
			if s == "rs:b" || s == "rs:d" || s == "rs:f" {
				p.Gaze = "right"
				p.HeadYaw -= 20
			}
		}
	}
	return p
}

// loadSignEnginePack reads a JSON language pack and merges it onto
// the built-in engine for its code (or the generic engine for a new
// language), so a pack only states what it codifies differently --
// typically signer-validated scope semantics. Unknown fields are
// rejected: a typo in a grammar pack must not pass silently.
func loadSignEnginePack(path string) (signLanguageEngine, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return signLanguageEngine{}, err
	}
	var pack signLanguageEngine
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&pack); err != nil {
		return signLanguageEngine{}, fmt.Errorf("engine pack %s: %w", path, err)
	}
	if pack.Code == "" {
		return signLanguageEngine{}, fmt.Errorf("engine pack %s: no code", path)
	}
	base, err := signEngineFor(pack.Code)
	if err != nil {
		base = genericSignEngine()
		base.Code = strings.ToLower(pack.Code)
	}
	merged := mergeSignEngine(base, pack)
	if err := merged.validate(); err != nil {
		return signLanguageEngine{}, fmt.Errorf("engine pack %s: %w", path, err)
	}
	return merged, nil
}

func mergeSignEngine(base, pack signLanguageEngine) signLanguageEngine {
	out := base
	if pack.Acronym != "" {
		out.Acronym = pack.Acronym
	}
	if pack.Name != "" {
		out.Name = pack.Name
	}
	if pack.Endonym != "" {
		out.Endonym = pack.Endonym
	}
	if pack.GlossLanguage != "" {
		out.GlossLanguage = pack.GlossLanguage
	}
	if len(pack.Mouthing) > 0 {
		out.Mouthing = pack.Mouthing
	}
	if pack.FingerspellingHands != 0 {
		out.FingerspellingHands = pack.FingerspellingHands
	}
	if pack.FingerspellingCharset != "" {
		out.FingerspellingCharset = pack.FingerspellingCharset
	}
	if pack.FingerspellingRate != 0 {
		out.FingerspellingRate = pack.FingerspellingRate
	}
	if len(pack.ManualAlphabet) > 0 {
		out.ManualAlphabet = map[string]signLetter{}
		for k, v := range base.ManualAlphabet {
			out.ManualAlphabet[k] = v
		}
		for k, v := range pack.ManualAlphabet {
			out.ManualAlphabet[k] = v
		}
	}
	if pack.NameSignConvention != "" {
		out.NameSignConvention = pack.NameSignConvention
	}
	if pack.FingerspellingPrefix != "" {
		out.FingerspellingPrefix = pack.FingerspellingPrefix
	}
	if pack.FingerspellingAltPrefix != "" {
		out.FingerspellingAltPrefix = pack.FingerspellingAltPrefix
	}
	if pack.LoanPrefix != "" {
		out.LoanPrefix = pack.LoanPrefix
	}
	if pack.ClassifierPrefix != "" {
		out.ClassifierPrefix = pack.ClassifierPrefix
	}
	if pack.PointingGloss != "" {
		out.PointingGloss = pack.PointingGloss
	}
	if len(pack.Aliases) > 0 {
		out.Aliases = pack.Aliases
	}
	if len(pack.Markers) > 0 {
		out.Markers = pack.Markers
	}
	if len(pack.Scopes) > 0 {
		out.Scopes = map[string]signScopeSemantics{}
		for k, v := range base.Scopes {
			out.Scopes[k] = v
		}
		for k, v := range pack.Scopes {
			out.Scopes[k] = v
		}
	}
	if len(pack.GlossAliases) > 0 {
		out.GlossAliases = map[string]string{}
		for k, v := range base.GlossAliases {
			out.GlossAliases[k] = v
		}
		for k, v := range pack.GlossAliases {
			out.GlossAliases[k] = v
		}
	}
	if len(pack.PointingShorthands) > 0 {
		out.PointingShorthands = map[string]string{}
		for k, v := range base.PointingShorthands {
			out.PointingShorthands[k] = v
		}
		for k, v := range pack.PointingShorthands {
			out.PointingShorthands[k] = v
		}
	}
	if pack.Status != "" {
		out.Status = pack.Status
	}
	if len(pack.Sources) > 0 {
		out.Sources = pack.Sources
	}
	if len(pack.Notes) > 0 {
		out.Notes = pack.Notes
	}
	return out
}

func (e signLanguageEngine) validate() error {
	for gloss, locus := range e.PointingShorthands {
		if gloss == "" || gloss != strings.ToUpper(gloss) {
			return fmt.Errorf("pointing shorthand %q: gloss must be uppercase", gloss)
		}
		if locus != "1" && locus != "2" {
			return fmt.Errorf("pointing shorthand %s -> %q: only the reserved person loci 1 (first) and 2 (second) may be shorthand targets", gloss, locus)
		}
	}
	if e.FingerspellingHands < 0 || e.FingerspellingHands > 2 {
		return fmt.Errorf("fingerspelling_hands %d, want 0, 1 or 2", e.FingerspellingHands)
	}
	for letter, def := range e.ManualAlphabet {
		if err := def.Spec.validate(); err != nil {
			return fmt.Errorf("manual alphabet %s: %w", letter, err)
		}
		if def.Motion != "" && def.Motion != "hook" && def.Motion != "trace" {
			return fmt.Errorf("manual alphabet %s: unknown motion %q", letter, def.Motion)
		}
	}
	for name, sem := range e.Scopes {
		switch sem.Brow {
		case "", "raise", "furrow":
		default:
			return fmt.Errorf("scope %s: unknown brow %q", name, sem.Brow)
		}
		switch sem.Eyelids {
		case "", "wide", "narrow", "closed":
		default:
			return fmt.Errorf("scope %s: unknown eyelids %q", name, sem.Eyelids)
		}
		switch sem.Mouth {
		case "", "open", "round", "teeth", "flat", "closed":
		default:
			return fmt.Errorf("scope %s: unknown mouth %q", name, sem.Mouth)
		}
	}
	return nil
}

// signEnginesJSON is the registry as codified data, for study/PDF
// generation and for examples/sign-languages.json (kept in sync by
// test, so the document cannot drift from the code).
func signEnginesJSON() ([]byte, error) {
	engines := append([]signLanguageEngine{genericSignEngine()}, builtinSignEngines()...)
	sort.Slice(engines, func(i, j int) bool { return engines[i].Code < engines[j].Code })
	return json.MarshalIndent(map[string]any{
		"note":    "Codified per-language gloss engines for SignScore. Scope semantics are schematic-unvalidated defaults until signer/researcher codification per language; structural facts (codes, gloss/mouthing language, fingerspelling handedness/charset, notation) are per engine with sources. No lexical forms.",
		"engines": engines,
	}, "", "  ")
}
