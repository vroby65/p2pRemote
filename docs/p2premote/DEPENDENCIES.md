# Dipendenze e provenienza

Il codice originale e il derivato sono distribuiti sotto la licenza AGPL-3.0 conservata in `LICENSE`. Autori e copyright originali rimangono nei rispettivi file. Consultare anche `THIRD_PARTY_LICENSES.md` per le dipendenze del prodotto originale.

Il prototipo Go usa Pion WebRTC v4 (MIT), Pion DataChannel (MIT) e Gorilla WebSocket (BSD-2-Clause); tutte le versioni esatte, comprese le dipendenze transitive, sono registrate in `poc/go.mod` e `poc/go.sum`. I file di licenza delle dipendenze rimangono nei moduli distribuiti dagli autori. L'autenticazione usa la libreria standard Go `crypto/tls` e `crypto/x509`.

Non sono incorporati sorgenti di MiroTalk: il client implementa il suo protocollo osservato. Nessun segreto di produzione è letto o distribuito. Eventuali pacchetti binari finali devono includere la licenza del progetto e gli avvisi applicabili delle dipendenze; la distribuzione del desktop integrato richiederà inoltre un accesso evidente al sorgente corrispondente dalla UI.
