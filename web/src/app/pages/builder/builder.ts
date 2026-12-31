import { CdkDrag, CdkDragHandle, CdkDropList } from '@angular/cdk/drag-drop';
import { DOCUMENT, NgTemplateOutlet } from '@angular/common';
import {
  afterNextRender,
  Component,
  computed,
  ElementRef,
  inject,
  Injector,
  OnInit,
  signal,
  viewChild,
} from '@angular/core';
import {
  AbstractControl,
  FormArray,
  FormControl,
  FormGroup,
  ReactiveFormsModule,
  ValidationErrors,
  Validators,
} from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { MatSelectModule } from '@angular/material/select';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { Workflow, WorkflowsService } from '@api';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError, UiError } from '../../core/api-errors';
import { Catalogue } from '../../core/catalogue';
import { Message, messages } from '../../core/form-errors';
import {
  ConditionForm,
  NodeForm,
  VisibleKey,
  conditionForm,
  nodeForm,
  storedNode,
  toWorkflowInput,
  visibleKeys,
} from './draft';
import { NodeEditor } from './node-editor';

type Load = 'loading' | 'ready' | 'failed';
type Branch = 'then' | 'else';

/** A problem shown in the summary, with the node or field it belongs to. */
interface Problem {
  readonly where: string;
  readonly message: Message;
}

@Component({
  selector: 'app-builder',
  imports: [
    CdkDrag,
    CdkDragHandle,
    CdkDropList,
    NgTemplateOutlet,
    ReactiveFormsModule,
    RouterLink,
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
    MatProgressBarModule,
    MatSelectModule,
    NodeEditor,
    TranslocoPipe,
  ],
  templateUrl: './builder.html',
  styleUrl: './builder.css',
})
export class Builder implements OnInit {
  private readonly api = inject(WorkflowsService);
  private readonly router = inject(Router);
  private readonly transloco = inject(TranslocoService);
  private readonly injector = inject(Injector);
  private readonly document = inject(DOCUMENT);
  private readonly summary = viewChild<ElementRef<HTMLElement>>('summary');
  protected readonly catalogue = inject(Catalogue);
  protected readonly messages = messages;

  /** The workflow being changed, or null when a new one is created. */
  private readonly workflowId = inject(ActivatedRoute).snapshot.paramMap.get('id');
  protected readonly editing = this.workflowId !== null;
  /** Read with the workflow and sent back: the server refuses a stale one (workflow_modified). */
  private version = 0;
  protected readonly active = signal(false);
  protected readonly loadError = signal<UiError | null>(null);
  protected readonly stale = signal(false);

  protected readonly load = signal<Load>('loading');
  protected readonly pending = signal(false);
  protected readonly problems = signal<readonly Problem[]>([]);

  protected readonly name = new FormControl('', {
    nonNullable: true,
    validators: [Validators.required, nameLength],
  });
  protected readonly trigger = nodeForm('trigger');
  protected readonly reactions = new FormArray<NodeForm>([]);
  protected readonly condition = signal<ConditionForm | null>(null);
  protected readonly branches: readonly Branch[] = ['then', 'else'];

  /** Node ids are never reused (contract): the counter only goes up. */
  private nextId = 1;
  /** Bumped when a node is added, removed or changes type: what each node can read changes. */
  private readonly revision = signal(0);

  constructor() {
    if (!this.editing) {
      this.reactions.push(nodeForm(this.newId()));
    }
  }

  ngOnInit(): void {
    void this.refresh();
  }

  protected async refresh(): Promise<void> {
    this.load.set('loading');
    this.loadError.set(null);
    if (!(await this.catalogue.load())) {
      this.load.set('failed');
      return;
    }
    if (this.workflowId) {
      try {
        this.fill(await firstValueFrom(this.api.getWorkflow(this.workflowId)));
      } catch (error: unknown) {
        this.loadError.set(toUiError(error));
        this.load.set('failed');
        return;
      }
    }
    this.load.set('ready');
  }

  /** Turns the workflow off so that it can be edited, then reads it again. */
  protected async deactivate(): Promise<void> {
    if (!this.workflowId || this.pending()) {
      return;
    }
    this.pending.set(true);
    try {
      await firstValueFrom(this.api.deactivateWorkflow(this.workflowId));
      await this.refresh();
    } catch (error: unknown) {
      this.showServerErrors(error);
      this.focusSummary();
    } finally {
      this.pending.set(false);
    }
  }

  /** Puts a stored workflow in the forms, keeping the ids of its nodes. */
  private fill(workflow: Workflow): void {
    const lookup = (type: string) => this.catalogue.nodeType(type);
    this.version = workflow.version;
    this.active.set(workflow.active);
    this.stale.set(false);
    this.problems.set([]);
    this.name.setValue(workflow.name);
    const trigger = storedNode({ id: 'trigger', ...workflow.trigger }, lookup);
    this.trigger.setControl('type', trigger.controls.type);
    this.trigger.setControl('params', trigger.controls.params);
    this.reactions.clear();
    workflow.reactions.forEach((node) => this.reactions.push(storedNode(node, lookup)));
    const stored = workflow.condition;
    if (stored) {
      const condition = conditionForm(stored.id);
      condition.patchValue({ ...stored.params, right: stored.params.right ?? '' });
      stored.then_reactions.forEach((n) => condition.controls.then.push(storedNode(n, lookup)));
      stored.else_reactions.forEach((n) => condition.controls.else.push(storedNode(n, lookup)));
      this.condition.set(condition);
    } else {
      this.condition.set(null);
    }
    // New nodes go on from the server's counter, never below it (contract).
    this.nextId = workflow.next_node_seq;
    this.revision.update((n) => n + 1);
  }

  protected changed(): void {
    this.revision.update((n) => n + 1);
    this.dropStaleComparison();
  }

  /**
   * A removed node, or one whose type changed, may take away the key the condition compares,
   * or change its type: the comparison is cleared rather than left pointing at nothing.
   */
  private dropStaleComparison(): void {
    const condition = this.condition();
    if (!condition) {
      return;
    }
    const { left, operator } = condition.controls;
    if (left.value !== '' && !this.conditionKeys().some((key) => key.path === left.value)) {
      condition.patchValue({ left: '', operator: '', right: '' });
    } else if (operator.value !== '' && !this.operators().some((o) => o.id === operator.value)) {
      condition.patchValue({ operator: '', right: '' });
    }
  }

  private newId(): string {
    return `node_${this.nextId++}`;
  }

  // --- What each node can read (ADR 0007): the trigger, then the nodes before it on its path.

  private readonly mainKeys = computed(() => {
    this.revision();
    return this.keysOf([this.trigger, ...this.reactions.controls]);
  });

  protected keysBefore(index: number): readonly VisibleKey[] {
    this.revision();
    return this.keysOf([this.trigger, ...this.reactions.controls.slice(0, index)]);
  }

  protected keysInBranch(branch: Branch, index: number): readonly VisibleKey[] {
    this.revision();
    const nodes = this.condition()?.controls[branch].controls.slice(0, index) ?? [];
    return [...this.mainKeys(), ...this.keysOf(nodes)];
  }

  /** The condition compares a key of the main chain: the branches come after it. */
  protected readonly conditionKeys = computed(() => this.mainKeys());

  private keysOf(nodes: readonly NodeForm[]): VisibleKey[] {
    const list = nodes.map((node) => node.getRawValue());
    return visibleKeys(list, (type) => this.catalogue.nodeType(type));
  }

  /** The keys the condition may compare, grouped by the node that publishes them. */
  protected readonly conditionGroups = computed(() => {
    // The trigger's label is translated in the template: translate() here would run before a
    // new language is loaded, and the computed would keep the raw key.
    const groups: { node: string; label: string | null; keys: VisibleKey[] }[] = [];
    for (const key of this.conditionKeys()) {
      let group = groups.find((g) => g.node === key.node);
      if (!group) {
        const label =
          key.node === 'trigger' ? null : `${key.node} · ${this.catalogue.name(key.nodeType)}`;
        group = { node: key.node, label, keys: [] };
        groups.push(group);
      }
      group.keys.push(key);
    }
    return groups;
  });

  /** The name of the compared key, shown in the closed field. */
  protected leftName(): string {
    const left = this.condition()?.controls.left.value;
    const key = this.conditionKeys().find((k) => k.path === left);
    return key ? this.keyName(key) : '';
  }

  /** The name of a published key, from the catalogue. */
  protected keyName(key: VisibleKey): string {
    const output = this.catalogue.nodeType(key.nodeType)?.outputs.find((o) => o.id === key.key);
    return output ? this.catalogue.text(output.name) : key.key;
  }

  // --- Editing.

  protected addReaction(): void {
    this.reactions.push(nodeForm(this.newId()));
    this.changed();
  }

  /** Said in a live region after a move, for screen reader users. */
  protected readonly moved = signal('');
  /**
   * Moves a reaction inside its list: the main chain or one branch, never from one to another.
   * What the moved node and its neighbours can read changes with their order: the server refuses
   * a key path to a node that now comes after (ADR 0007), and the summary names it.
   */
  protected move(
    list: FormArray<NodeForm>,
    from: number,
    to: number,
    labelKey: string,
    keepFocus = true,
  ): void {
    if (from === to || to < 0 || to >= list.length) {
      return;
    }
    const node = list.at(from);
    list.removeAt(from, { emitEvent: false });
    list.insert(to, node);
    this.changed();
    const id = node.controls.id.value;
    // The label of the node gives its list and its new position: « Si vrai · réaction 1 · node_4 ».
    const label = this.transloco.translate(labelKey, { n: to + 1, id });
    this.moved.set(this.transloco.translate('builder.moved', { node: label }));
    if (keepFocus) {
      // The moved node's buttons leave the DOM and come back: the focus goes back to the one
      // that moved it, or to the other one once the node reaches an end (WCAG 2.4.3).
      const goingUp = to < from;
      afterNextRender(() => this.focusMoveButton(id, goingUp), { injector: this.injector });
    }
  }

  protected drop(
    list: FormArray<NodeForm>,
    event: { previousIndex: number; currentIndex: number },
    labelKey: string,
  ): void {
    this.move(list, event.previousIndex, event.currentIndex, labelKey, false);
  }

  private focusMoveButton(id: string, up: boolean): void {
    const preferred = this.document.getElementById(`${id}-${up ? 'up' : 'down'}`);
    const other = this.document.getElementById(`${id}-${up ? 'down' : 'up'}`);
    const target =
      preferred instanceof HTMLButtonElement && !preferred.disabled ? preferred : other;
    target?.focus();
  }

  protected removeReaction(index: number): void {
    this.reactions.removeAt(index);
    this.changed();
  }

  protected addCondition(): void {
    const condition = conditionForm(this.newId());
    condition.controls.then.push(nodeForm(this.newId()));
    this.condition.set(condition);
    this.changed();
  }

  protected removeCondition(): void {
    const condition = this.condition();
    const inBranches =
      (condition?.controls.then.length ?? 0) + (condition?.controls.else.length ?? 0);
    const question = this.transloco.translate('builder.confirmRemoveCondition', {
      count: inBranches,
    });
    if (inBranches > 0 && !this.document.defaultView?.confirm(question)) {
      return;
    }
    this.condition.set(null);
    this.changed();
  }

  protected addToBranch(branch: Branch): void {
    this.condition()?.controls[branch].push(nodeForm(this.newId()));
    this.changed();
  }

  protected removeFromBranch(branch: Branch, index: number): void {
    this.condition()?.controls[branch].removeAt(index);
    this.changed();
  }

  /** The operators allowed for the type of the chosen left key. */
  protected readonly operators = computed(() => {
    this.revision();
    const left = this.condition()?.controls.left.value;
    const key = this.conditionKeys().find((k) => k.path === left);
    return key ? this.catalogue.operators(key.type) : [];
  });

  protected leftChanged(): void {
    const condition = this.condition();
    condition?.controls.operator.setValue('');
    condition?.controls.right.setValue('');
    this.changed();
  }

  protected needsRight(): boolean {
    const operator = this.condition()?.controls.operator.value;
    return this.operators().find((o) => o.id === operator)?.operand ?? false;
  }

  /** The type of the compared key, for the format hint of the value (ADR 0009). */
  protected leftType(): string {
    const left = this.condition()?.controls.left.value;
    return this.conditionKeys().find((key) => key.path === left)?.type ?? '';
  }

  // --- Saving.

  protected async save(): Promise<void> {
    const forms: AbstractControl[] = [this.name, this.trigger, this.reactions];
    const condition = this.condition();
    if (condition) {
      forms.push(condition);
      const right = condition.controls.right;
      if (this.needsRight()) {
        right.setValidators(Validators.required);
      } else {
        right.clearValidators();
        right.setValue('');
      }
    }
    // The errors of the previous answer are the server's: the fix may be on another node,
    // so they must not stop this attempt. The server says again what is still wrong.
    forms.forEach((form) => recheck(form));
    forms.forEach((form) => form.markAllAsTouched());
    if (forms.some((form) => form.invalid)) {
      this.problems.set(this.localProblems());
      this.focusSummary();
      return;
    }
    if (this.pending()) {
      return;
    }
    this.pending.set(true);
    this.problems.set([]);
    try {
      const input = toWorkflowInput(
        this.name.value,
        this.trigger,
        this.reactions,
        condition,
        (type) => this.catalogue.nodeType(type),
      );
      if (this.workflowId) {
        await firstValueFrom(
          this.api.updateWorkflow(this.workflowId, { ...input, version: this.version }),
        );
      } else {
        await firstValueFrom(this.api.createWorkflow(input));
      }
      await this.router.navigateByUrl('/workflows');
    } catch (error: unknown) {
      this.showServerErrors(error);
      this.focusSummary();
    } finally {
      this.pending.set(false);
    }
  }

  /** The fields that block the save, named like the server's errors in the summary. */
  private localProblems(): Problem[] {
    const problems: Problem[] = [];
    const add = (where: string, field: string, control: AbstractControl) => {
      for (const message of messages(control)) {
        const text = this.transloco.translate(message.key, message.params);
        problems.push({
          where,
          message: { key: 'builder.problemField', params: { field, message: text } },
        });
      }
    };
    const t = (key: string) => this.transloco.translate(key);
    add('', t('builder.name'), this.name);
    const nodes: [NodeForm, string][] = [[this.trigger, t('builder.trigger')]];
    const condition = this.condition();
    const lists: [readonly NodeForm[], string][] = [[this.reactions.controls, 'builder.reactionN']];
    if (condition) {
      lists.push([condition.controls.then.controls, 'builder.thenN']);
      lists.push([condition.controls.else.controls, 'builder.elseN']);
    }
    for (const [list, key] of lists) {
      list.forEach((node, i) => {
        const id = node.controls.id.value;
        nodes.push([node, this.transloco.translate(key, { n: i + 1, id })]);
      });
    }
    for (const [node, label] of nodes) {
      add(label, t('builder.type'), node.controls.type);
      const spec = this.catalogue.nodeType(node.controls.type.value);
      for (const [id, control] of Object.entries(node.controls.params.controls)) {
        const param = spec?.params.find((p) => p.id === id);
        add(label, param ? this.catalogue.text(param.name) : id, control);
      }
    }
    if (condition) {
      const where = t('builder.condition');
      add(where, t('builder.left'), condition.controls.left);
      add(where, t('builder.operator'), condition.controls.operator);
      add(where, t('builder.right'), condition.controls.right);
    }
    return problems;
  }

  /** Puts each error of the server under its field, and lists all of them in the summary. */
  private showServerErrors(error: unknown): void {
    const uiError = toUiError(error);
    // Changed elsewhere since it was read: saving again would fail the same way.
    this.stale.set(uiError.code === 'workflow_modified');
    if (uiError.fields.length === 0) {
      this.problems.set([{ where: '', message: { key: uiError.key, params: {} } }]);
      return;
    }
    const problems = uiError.fields.map((field) => {
      const message =
        field.params['reason'] && field.key === 'errors.validation.invalid_param_value'
          ? { key: 'builder.errors.refusedBecause', params: { reason: field.params['reason'] } }
          : { key: field.key, params: this.withNames(field.params) };
      const target = this.locate(field.path);
      if (target.control) {
        const previous = (target.control.errors?.['server'] as Message[] | undefined) ?? [];
        target.control.setErrors({ server: [...previous, message] });
        target.control.markAsTouched();
      }
      return { where: target.where, message };
    });
    this.problems.set(problems);
  }

  /** The service and node type ids in a message, named from the catalogue. */
  private withNames(params: Readonly<Record<string, string>>): Record<string, string> {
    const named = { ...params };
    if (named['service']) {
      named['service'] = this.catalogue.name(named['service']);
    }
    return named;
  }

  /** Finds the field an error path names: `name`, `trigger.params.repo`, `node_2.type`… */
  private locate(path: string): { where: string; control: AbstractControl | null } {
    const [head, ...rest] = path.split('.');
    if (head === 'name') {
      return { where: this.transloco.translate('builder.name'), control: this.name };
    }
    const condition = this.condition();
    if (condition && head === condition.controls.id.value) {
      const field = rest[0] === 'params' ? condition.get(rest[1] ?? '') : null;
      return { where: this.transloco.translate('builder.condition'), control: field ?? condition };
    }
    const found = this.findNode(head);
    if (!found) {
      return { where: '', control: null };
    }
    return { where: found.label, control: found.node.get(rest.join('.')) ?? found.node };
  }

  private findNode(id: string): { node: NodeForm; label: string } | null {
    if (id === 'trigger') {
      return { node: this.trigger, label: this.transloco.translate('builder.trigger') };
    }
    const lists: [readonly NodeForm[], string][] = [[this.reactions.controls, 'builder.reactionN']];
    const condition = this.condition();
    if (condition) {
      lists.push([condition.controls.then.controls, 'builder.thenN']);
      lists.push([condition.controls.else.controls, 'builder.elseN']);
    }
    for (const [nodes, key] of lists) {
      const index = nodes.findIndex((node) => node.controls.id.value === id);
      if (index >= 0) {
        const label = this.transloco.translate(key, { n: index + 1, id });
        return { node: nodes[index], label };
      }
    }
    return null;
  }

  private focusSummary(): void {
    afterNextRender(() => this.summary()?.nativeElement.focus(), { injector: this.injector });
  }
}

/** Runs the validators of every field again, which drops the errors set by the server. */
function recheck(control: AbstractControl): void {
  if (control instanceof FormGroup || control instanceof FormArray) {
    Object.values(control.controls as Record<string, AbstractControl>).forEach(recheck);
  }
  control.updateValueAndValidity({ emitEvent: false });
}

/** 1 to 100 characters, counted as the server counts them (code points, not UTF-16). */
function nameLength(control: AbstractControl<string>): ValidationErrors | null {
  return [...control.value].length > 100
    ? { message: { key: 'errors.validation.name_too_long', params: { max: '100' } } }
    : null;
}
