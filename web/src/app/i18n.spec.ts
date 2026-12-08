import en from '../../public/i18n/en.json';
import fr from '../../public/i18n/fr.json';

function leaves(value: object, prefix = ''): [string, unknown][] {
  return Object.entries(value).flatMap(([key, child]): [string, unknown][] =>
    typeof child === 'object' && child !== null
      ? leaves(child as object, `${prefix}${key}.`)
      : [[`${prefix}${key}`, child]],
  );
}

describe('translations', () => {
  it('have the same keys in French and English', () => {
    const keys = (file: object) =>
      leaves(file)
        .map(([key]) => key)
        .sort();
    expect(keys(en)).toEqual(keys(fr));
  });

  it('have no empty text', () => {
    const empty = [...leaves(fr), ...leaves(en)].filter(([, text]) => text === '');
    expect(empty).toEqual([]);
  });
});
