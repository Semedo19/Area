import { AboutNodeType } from '@api';

/** A key published by a node, ready to be shown. */
export interface PublishedValue {
  readonly id: string;
  readonly name: string;
  readonly value: unknown;
  readonly type: string | undefined;
}

/**
 * The keys a node published, in the order of the catalogue, then those it does not know: a node
 * type may have changed since the run (ADR 0012). A missing optional key is absent (ADR 0009).
 */
export function publishedValues(
  outputs: Readonly<Record<string, unknown>> | undefined,
  type: AboutNodeType | undefined,
  text: (texts: Readonly<Record<string, string>>) => string,
): readonly PublishedValue[] {
  const values = outputs ?? {};
  const declared = (type?.outputs ?? []).filter((output) => Object.hasOwn(values, output.id));
  const known = new Set(declared.map((output) => output.id));
  return [
    ...declared.map((output) => ({
      id: output.id,
      name: text(output.name) || output.id,
      value: values[output.id],
      type: output.type,
    })),
    ...Object.keys(values)
      .filter((id) => !known.has(id))
      .map((id) => ({ id, name: id, value: values[id], type: undefined })),
  ];
}

/** A date of the API in the language and time zone of the user; as given if it cannot be read. */
export function formatDate(date: string, lang: string): string {
  const parsed = new Date(date);
  return Number.isNaN(parsed.getTime())
    ? date
    : new Intl.DateTimeFormat(lang, { dateStyle: 'long', timeStyle: 'medium' }).format(parsed);
}

/** The text of a published value: text, number, boolean, date or list of texts (contract). */
export function formatValue(
  { value, type }: Pick<PublishedValue, 'value' | 'type'>,
  lang: string,
  words: { readonly yes: string; readonly no: string; readonly empty: string },
): string {
  if (typeof value === 'boolean') {
    return value ? words.yes : words.no;
  }
  if (typeof value === 'number') {
    // Not grouped: a number is often an identifier, such as that of an issue.
    return new Intl.NumberFormat(lang, { maximumFractionDigits: 20, useGrouping: false }).format(
      value,
    );
  }
  if (type === 'datetime' && typeof value === 'string') {
    return formatDate(value, lang);
  }
  const text = Array.isArray(value) ? value.join(', ') : String(value ?? '');
  return text === '' ? words.empty : text;
}
