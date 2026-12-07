// Colours of the lines the diagrams draw. The legend's swatches in
// style.css (.link-*) use the same values.
import type { LinkStyle } from '../labels';

/** How each kind of link is drawn. */
export const LINK_COLORS: Record<LinkStyle, string> = {
  import: '#5b7f8a',
  call: '#7a55b8',
  start: '#2f9e6e',
};

/** Links to libraries from outside the repository. */
export const EXTERNAL_COLOR = '#9aaab0';
