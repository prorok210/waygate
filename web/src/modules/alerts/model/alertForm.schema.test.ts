import { describe, expect, it } from 'vitest';
import {
  alertRuleFormSchema,
  buildCreateAlertMutePayload,
  buildCreateAlertRulePayload,
  buildPatchAlertRulePayload,
  createAlertMuteFormDefaultValues,
  createAlertMuteFormSchema,
  createAlertRuleFormDefaultValues,
} from './alertForm.schema';
import { MAX_MUTE_DURATION_SEC } from './alertMetadata';

describe('alertForm.schema', () => {
  describe('alertRuleFormSchema', () => {
    it('rejects empty name, control chars, empty threshold, and negative/non-integer duration', () => {
      const defaults = createAlertRuleFormDefaultValues(null);

      const bad = alertRuleFormSchema.safeParse({
        ...defaults,
        name: '  ',
        thresholdInput: '',
        durationSecInput: '-1',
      });
      expect(bad.success).toBe(false);
      if (!bad.success) {
        const byField = Object.fromEntries(bad.error.issues.map((i) => [i.path[0], i.message]));
        expect(byField).toEqual({
          name: 'valNameLength',
          thresholdInput: 'valThresholdRequired',
          durationSecInput: 'valDurationInteger',
        });
      }

      const ctrl = alertRuleFormSchema.safeParse({
        ...defaults,
        name: 'High\nCPU',
        thresholdInput: 'NaN',
        durationSecInput: '',
      });
      expect(ctrl.success).toBe(false);
      if (!ctrl.success) {
        const byField = Object.fromEntries(ctrl.error.issues.map((i) => [i.path[0], i.message]));
        expect(byField).toEqual({
          name: 'valNameControl',
          thresholdInput: 'valThresholdFinite',
          durationSecInput: 'valDurationRequired',
        });
      }
    });

    it('accepts explicit 0 threshold and 0 duration and omits immutable metric/operator for builtins', () => {
      const values = {
        ...createAlertRuleFormDefaultValues(null),
        name: 'Zero threshold rule',
        thresholdInput: '0',
        durationSecInput: '0',
        clearMute: true,
      };
      expect(alertRuleFormSchema.safeParse(values).success).toBe(true);
      expect(buildCreateAlertRulePayload(values)).toEqual({
        name: 'Zero threshold rule',
        metric: 'cpu_pct',
        operator: '>',
        threshold: 0,
        duration_sec: 0,
        severity: 'warning',
        enabled: true,
      });

      const builtinPatch = buildPatchAlertRulePayload(values, true);
      expect(builtinPatch).toEqual({
        name: 'Zero threshold rule',
        threshold: 0,
        duration_sec: 0,
        severity: 'warning',
        enabled: true,
        muted_until: null,
      });
      expect(builtinPatch.metric).toBeUndefined();
      expect(builtinPatch.operator).toBeUndefined();
    });
  });

  describe('createAlertMuteFormSchema', () => {
    const fixedNow = Date.parse('2026-12-01T12:00:00Z');

    it('requires at least one target and enforces custom duration 1..MAX_MUTE_DURATION_SEC bounds', () => {
      const schema = createAlertMuteFormSchema(fixedNow);
      const defaults = createAlertMuteFormDefaultValues(null, null);

      const noTarget = schema.safeParse(defaults);
      expect(noTarget.success).toBe(false);
      if (!noTarget.success) {
        expect(noTarget.error.issues).toEqual([
          expect.objectContaining({ path: [], message: 'valTargetRequired' }),
        ]);
      }

      const tooHigh = schema.safeParse({
        ...defaults,
        nodeId: '1',
        preset: 'custom',
        customMode: 'duration',
        durationSecInput: String(MAX_MUTE_DURATION_SEC + 1),
      });
      expect(tooHigh.success).toBe(false);
      if (!tooHigh.success) {
        expect(tooHigh.error.issues[0]?.message).toBe('valDurationRange');
      }
    });

    it('validates custom until timestamp bounds and builds normalized ISO payload', () => {
      const schema = createAlertMuteFormSchema(fixedNow);
      const defaults = createAlertMuteFormDefaultValues(2, null);

      const past = schema.safeParse({
        ...defaults,
        preset: 'custom',
        customMode: 'until',
        untilInput: '2026-12-01T11:00:00Z',
      });
      expect(past.success).toBe(false);
      if (!past.success) {
        expect(past.error.issues[0]?.message).toBe('valUntilFuture');
      }

      const beyondMax = schema.safeParse({
        ...defaults,
        preset: 'custom',
        customMode: 'until',
        untilInput: '2027-02-01T12:00:00Z',
      });
      expect(beyondMax.success).toBe(false);
      if (!beyondMax.success) {
        expect(beyondMax.error.issues[0]?.message).toBe('valUntilMax');
      }

      const validNaiveUtc = schema.safeParse({
        ...defaults,
        preset: 'custom',
        customMode: 'until',
        untilInput: '2026-12-01T14:30',
        reason: '  Maintenance  ',
      });
      expect(validNaiveUtc.success).toBe(true);
      if (validNaiveUtc.success) {
        expect(buildCreateAlertMutePayload(validNaiveUtc.data)).toEqual({
          preset: 'custom',
          rule_id: 2,
          reason: 'Maintenance',
          until: '2026-12-01T14:30:00.000Z',
        });
      }
    });
  });
});
