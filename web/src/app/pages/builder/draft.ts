import {
  AbstractControl,
  FormArray,
  FormControl,
  FormGroup,
  ValidationErrors,
  Validators,
} from '@angular/forms';
import { AboutNodeType, AboutParam, ReactionNode, WorkflowInput } from '@api';

/** Raw value of a parameter field: text for every type, except a checkbox for a boolean. */
export type ParamValue = string | boolean;

export type NodeForm = FormGroup<{
  id: FormControl<string>;
  type: FormControl<string>;
  params: FormGroup<Record<string, FormControl<ParamValue>>>;
}>;

export type ConditionForm = FormGroup<{
  id: FormControl<string>;
  left: FormControl<string>;
  operator: FormControl<string>;
  right: FormControl<string>;
  then: FormArray<NodeForm>;
  else: FormArray<NodeForm>;
}>;

/** A key that a node publishes, as a later node can read it (ADR 0007). */
export interface VisibleKey {
  readonly node: string;
  readonly nodeType: string;
  readonly key: string;
  readonly type: string;
  readonly path: string;
}

type Lookup = (typeId: string) => AboutNodeType | undefined;

/** A decimal number with a point (ADR 0009): no hexadecimal, no exponent. */
const DECIMAL = /^-?\d+(\.\d+)?$/;

const LONE_KEY_PATH = /^\{\{\s*[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\s*\}\}$/;

export function nodeForm(id: string): NodeForm {
  return new FormGroup({
    id: new FormControl(id, { nonNullable: true }),
    type: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    params: new FormGroup<Record<string, FormControl<ParamValue>>>({}),
  });
}

export function conditionForm(id: string): ConditionForm {
  return new FormGroup({
    id: new FormControl(id, { nonNullable: true }),
    left: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    operator: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    right: new FormControl('', { nonNullable: true }),
    then: new FormArray<NodeForm>([]),
    else: new FormArray<NodeForm>([]),
  });
}

/** Replaces the parameter fields of a node with those its new type declares. */
export function setNodeType(node: NodeForm, spec: AboutNodeType | undefined): void {
  const params = new FormGroup<Record<string, FormControl<ParamValue>>>({});
  for (const param of spec?.params ?? []) {
    params.addControl(param.id, paramControl(param));
  }
  node.setControl('params', params);
}

function paramControl(param: AboutParam): FormControl<ParamValue> {
  if (param.type === 'boolean') {
    return new FormControl<ParamValue>(false, { nonNullable: true });
  }
  const validators = [param.required ? Validators.required : Validators.nullValidator];
  if (param.type === 'number') {
    validators.push(numberOrKeyPath);
  }
  return new FormControl<ParamValue>('', { nonNullable: true, validators });
}

/** A number parameter takes a number, or a lone key path of type number (contract). */
function numberOrKeyPath(control: AbstractControl<ParamValue>): ValidationErrors | null {
  const value = String(control.value).trim();
  if (value === '' || LONE_KEY_PATH.test(value) || DECIMAL.test(value)) {
    return null;
  }
  return { message: { key: 'builder.errors.number', params: { example: '{{ trigger.number }}' } } };
}

/** The keys published by the nodes, in order: what a node placed after them can read. */
export function visibleKeys(
  nodes: readonly { readonly id: string; readonly type: string }[],
  lookup: Lookup,
): VisibleKey[] {
  return nodes.flatMap(({ id, type }) =>
    (lookup(type)?.outputs ?? []).map((output) => ({
      node: id,
      nodeType: type,
      key: output.id,
      type: output.type,
      path: `{{ ${id}.${output.id} }}`,
    })),
  );
}

/** Converts the raw values of the fields to the JSON values the contract expects. */
export function toParams(
  spec: AboutNodeType | undefined,
  raw: Readonly<Record<string, ParamValue>>,
): Record<string, unknown> {
  const params: Record<string, unknown> = {};
  for (const param of spec?.params ?? []) {
    const value = raw[param.id];
    if (typeof value === 'boolean') {
      params[param.id] = value;
      continue;
    }
    const text = param.type === 'string' ? (value ?? '') : (value ?? '').trim();
    if (text === '') {
      // An empty optional parameter is dropped; an empty required one is left to the
      // server, which names it (missing_param).
      continue;
    }
    params[param.id] = convert(param.type, text);
  }
  return params;
}

function convert(type: string, text: string): unknown {
  if (type !== 'string' && LONE_KEY_PATH.test(text)) {
    return text;
  }
  switch (type) {
    case 'number':
      return Number(text);
    case 'string_list':
      return text
        .split('\n')
        .map((item) => item.trim())
        .filter((item) => item !== '');
    default:
      return text;
  }
}

function toNode(node: NodeForm, lookup: Lookup): ReactionNode {
  const { id, type, params } = node.getRawValue();
  return { id, type, params: toParams(lookup(type), params) };
}

export function toWorkflowInput(
  name: string,
  trigger: NodeForm,
  reactions: FormArray<NodeForm>,
  condition: ConditionForm | null,
  lookup: Lookup,
): WorkflowInput {
  const { type, params } = trigger.getRawValue();
  const input: WorkflowInput = {
    name: name.trim(),
    trigger: { type, params: toParams(lookup(type), params) },
    reactions: reactions.controls.map((node) => toNode(node, lookup)),
  };
  if (condition) {
    const { id, left, operator, right } = condition.getRawValue();
    input.condition = {
      id,
      params: right.trim() === '' ? { left, operator } : { left, operator, right: right.trim() },
      then_reactions: condition.controls.then.controls.map((node) => toNode(node, lookup)),
      else_reactions: condition.controls.else.controls.map((node) => toNode(node, lookup)),
    };
  }
  return input;
}

/** The field values for the stored values of a node: the inverse of toParams. */
export function fromParams(
  spec: AboutNodeType | undefined,
  params: Readonly<Record<string, unknown>>,
): Record<string, ParamValue> {
  const raw: Record<string, ParamValue> = {};
  for (const param of spec?.params ?? []) {
    const value = params[param.id];
    if (value === undefined || value === null) {
      continue;
    }
    if (param.type === 'boolean' && typeof value === 'boolean') {
      raw[param.id] = value;
    } else if (Array.isArray(value)) {
      raw[param.id] = value.map(String).join('\n');
    } else {
      raw[param.id] = String(value);
    }
  }
  return raw;
}

/** A node form holding a stored node: its id, its type, then the fields of that type. */
export function storedNode(
  node: { readonly id: string; readonly type: string; readonly params: Record<string, unknown> },
  lookup: Lookup,
): NodeForm {
  const form = nodeForm(node.id);
  const spec = lookup(node.type);
  form.controls.type.setValue(node.type);
  setNodeType(form, spec);
  form.controls.params.patchValue(fromParams(spec, node.params));
  return form;
}
