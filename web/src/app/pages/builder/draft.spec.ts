import { FormArray } from '@angular/forms';
import { AboutNodeType } from '@api';
import {
  conditionForm,
  fromParams,
  nodeForm,
  setNodeType,
  toParams,
  toWorkflowInput,
  visibleKeys,
} from './draft';

const text = (s: string) => ({ fr: s, en: s });

const issueOpened = {
  id: 'github.issue_opened',
  name: text('New issue'),
  description: text(''),
  deprecated: false,
  params: [
    { id: 'repo', type: 'string', required: true, name: text('Repo'), description: text('') },
  ],
  outputs: [
    { id: 'title', type: 'string', optional: false, name: text('Title') },
    { id: 'number', type: 'number', optional: false, name: text('Number') },
  ],
} as AboutNodeType;

const kitchenSink = {
  id: 'demo.all_types',
  name: text('All types'),
  description: text(''),
  deprecated: false,
  params: [
    { id: 'count', type: 'number', required: true, name: text('Count'), description: text('') },
    { id: 'tags', type: 'string_list', required: false, name: text('Tags'), description: text('') },
    { id: 'urgent', type: 'boolean', required: false, name: text('Urgent'), description: text('') },
    { id: 'note', type: 'string', required: false, name: text('Note'), description: text('') },
  ],
  outputs: [],
} as AboutNodeType;

const lookup = (id: string) =>
  ({ [issueOpened.id]: issueOpened, [kitchenSink.id]: kitchenSink })[id];

describe('builder draft', () => {
  it('converts each field to the JSON type of its parameter', () => {
    expect(
      toParams(kitchenSink, { count: ' 3 ', tags: 'bug\n\n urgent \n', urgent: true, note: '' }),
    ).toEqual({ count: 3, tags: ['bug', 'urgent'], urgent: true });
  });

  it('keeps a lone key path as text in a parameter of another type', () => {
    expect(toParams(kitchenSink, { count: '{{ trigger.number }}', urgent: false })).toEqual({
      count: '{{ trigger.number }}',
      urgent: false,
    });
  });

  it('accepts a number or a lone key path in a number field, and nothing else', () => {
    const node = nodeForm('node_1');
    setNodeType(node, kitchenSink);
    const count = node.controls.params.controls['count'];
    for (const ok of ['12', '-1.5', '{{ trigger.number }}']) {
      count.setValue(ok);
      expect(count.valid).toBe(true);
    }
    count.setValue('twelve {{ trigger.number }}');
    expect(count.errors?.['message']).toBeTruthy();
  });

  it('lists the keys of the nodes in order, as key paths', () => {
    expect(
      visibleKeys([{ id: 'trigger', type: 'github.issue_opened' }], lookup).map((k) => k.path),
    ).toEqual(['{{ trigger.title }}', '{{ trigger.number }}']);
  });

  it('builds the workflow input, without right for an operator that takes none', () => {
    const trigger = nodeForm('trigger');
    trigger.controls.type.setValue('github.issue_opened');
    setNodeType(trigger, issueOpened);
    trigger.controls.params.controls['repo'].setValue('octo/demo');
    const condition = conditionForm('node_2');
    condition.patchValue({ left: '{{ trigger.title }}', operator: 'is_not_empty' });
    expect(
      toWorkflowInput(' Demo ', trigger, new FormArray([nodeForm('node_1')]), condition, lookup),
    ).toEqual({
      name: 'Demo',
      trigger: { type: 'github.issue_opened', params: { repo: 'octo/demo' } },
      reactions: [{ id: 'node_1', type: '', params: {} }],
      condition: {
        id: 'node_2',
        params: { left: '{{ trigger.title }}', operator: 'is_not_empty' },
        then_reactions: [],
        else_reactions: [],
      },
    });
  });

  it('reads back the values it writes: number, list, boolean and key path', () => {
    const stored = {
      count: 3.5,
      tags: ['bug', 'urgent'],
      urgent: true,
      note: 'Salut {{ trigger.title }}',
    };
    expect(toParams(kitchenSink, fromParams(kitchenSink, stored))).toEqual(stored);
    const byKeyPath = { count: '{{ trigger.number }}', urgent: false };
    expect(toParams(kitchenSink, fromParams(kitchenSink, byKeyPath))).toEqual(byKeyPath);
  });
});
