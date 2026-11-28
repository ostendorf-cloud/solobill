// The shape of the terms text. The text itself is site content, written for
// this service in both languages (terms.de.ts, terms.en.ts). govue ships no
// legal text, only the page shell, see views/TermsView.vue.

/** A note for the owner inside the draft. Both kinds render visibly, with the
 *  labels "OWNER DECISION:" and "NOT VERIFIED:", until the owner resolves
 *  them and the note is removed from the text. */
export interface TermsNote {
  /** decision: a choice or a fact only the owner can supply, or a lawyer
   *  question. unverified: a statement the code does not prove. */
  kind: 'decision' | 'unverified'
  text: string
}

/** One numbered paragraph of a section. */
export interface TermsItem {
  text: string
  bullets?: string[]
  notes?: TermsNote[]
}

export interface TermsSection {
  title: string
  /** Notes before the numbered paragraphs, for a section the owner has to
   *  decide as a whole. */
  notes?: TermsNote[]
  items: TermsItem[]
}

export interface TermsText {
  sections: TermsSection[]
  /** The last line: the date and version of the terms. */
  stand: { text: string; notes: TermsNote[] }
}
