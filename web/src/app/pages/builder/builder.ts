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
  ReactiveFormsModule,
  Validators,
} from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { Router, RouterLink } from '@angular/router';
import { WorkflowsService } from '@api';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError } from '../../core/api-errors';
import { Catalogue } from '../../core/catalogue';
import { Message, messages } from '../../core/form-errors';
import {
  ConditionForm,
  conditionForm,
  NodeForm,
  nodeForm,
  toWorkflowInput,
  VisibleKey,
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
    ReactiveFormsModule,
    RouterLink,
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
    MatProgressBarModule,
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
  private readonly summary = viewChild<ElementRef<HTMLElement>>('summary');
  protected readonly catalogue = inject(Catalogue);
  protected readonly messages = messages;

  protected readonly load = signal<Load>('loading');
  protected readonly pending = signal(false);
  protected readonly problems = signal<readonly Problem[]>([]);

  protected readonly name = new FormControl('', {
    nonNullable: true,
    validators: [Validators.required, Validators.maxLength(100)],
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
    this.reactions.push(nodeForm(this.newId()));
  }

  ngOnInit(): void {
    void this.refresh();
  }

  protected async refresh(): Promise<void> {
    this.load.set('loading');
    this.load.set((await this.catalogue.load()) ? 'ready' : 'failed');
  }

  protected changed(): void {
    this.revision.update((n) => n + 1);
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

  protected keyLabel(key: VisibleKey): string {
    const output = this.catalogue.nodeType(key.nodeType)?.outputs.find((o) => o.id === key.key);
    const node = key.node === 'trigger' ? this.transloco.translate('builder.trigger') : key.node;
    return `${node} · ${output ? this.catalogue.text(output.name) : key.key}`;
  }

  // --- Editing.

  protected addReaction(): void {
    this.reactions.push(nodeForm(this.newId()));
    this.changed();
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

  // --- Saving.

  protected async save(): Promise<void> {
    const forms: AbstractControl[] = [this.name, this.trigger, this.reactions];
    const condition = this.condition();
    if (condition) {
      forms.push(condition);
      if (!this.needsRight()) {
        condition.controls.right.setValue('');
      }
    }
    forms.forEach((form) => form.markAllAsTouched());
    if (forms.some((form) => form.invalid)) {
      this.problems.set([{ where: '', message: { key: 'builder.errors.fix', params: {} } }]);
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
      await firstValueFrom(this.api.createWorkflow(input));
      await this.router.navigateByUrl('/workflows');
    } catch (error: unknown) {
      this.showServerErrors(error);
      this.focusSummary();
    } finally {
      this.pending.set(false);
    }
  }

  /** Puts each error of the server under its field, and lists all of them in the summary. */
  private showServerErrors(error: unknown): void {
    const uiError = toUiError(error);
    if (uiError.fields.length === 0) {
      this.problems.set([{ where: '', message: { key: uiError.key, params: {} } }]);
      return;
    }
    const problems = uiError.fields.map((field) => {
      const message = { key: field.key, params: this.withNames(field.params) };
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
        return { node: nodes[index], label: this.transloco.translate(key, { n: index + 1 }) };
      }
    }
    return null;
  }

  private focusSummary(): void {
    afterNextRender(() => this.summary()?.nativeElement.focus(), { injector: this.injector });
  }
}
