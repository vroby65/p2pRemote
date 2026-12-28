import test from 'node:test';
import assert from 'node:assert/strict';
import { t } from '../web/i18n.js';

test('desktop labels are always in English', () => {
  assert.equal(t('stage.aria'), 'Remote desktop');
});
