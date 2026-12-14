# Content

Game content as YAML (D13 in `docs/architecture.md`). The owner's copy is the **Spanish edition**; it is transcribed and translated into the official English terms. This file says how the terms are mapped. A later milestone decides where game texts live (original and transcription).

## Terms

| Spanish edition | In `content/` |
|---|---|
| Cordura | Sanity |
| Resistencia | Stamina |
| Concentración | Focus |
| Velocidad / Discreción | Speed / Sneak |
| Pelea / Voluntad | Fight / Will |
| Saber / Suerte | Lore / Luck |
| Robusto | Tough (Michael McGlen's ability) |
| Investigación | Investigation (Mandy Thompson's ability) |
| Muelles | River Docks |
| Lo Innombrable | The Unnamable |
| Isla Ignota | Unvisited Isle |

The other place names (Library, Administration, Science Building, Merchant District, Miskatonic U.) use the English edition names; their Spanish counterparts were not recorded and the mapping is not yet verified against the photos.

## Investigators

Each slider position is `[first skill, second skill]` of its pair (Speed/Sneak, Fight/Will, Lore/Luck), from the first position to the last.

## Card ids

Encounter cards are `<district>-N`, where N is the photo number of the card (e.g. `merchant-district-3`). Ids are slugs (D13).
