import { expect, type Locator, type Page } from '@playwright/test';

function escapeCssAttrValue(value: string): string {
  return value.replace(/\\/g, '\\\\').replace(/"/g, '\\"');
}

/**
 * Selects an option by its underlying `value` (matching `data-option-value` on SelectItem)
 * on a custom Waygate `@base-ui/react` `Select` trigger (`role="combobox"`).
 */
export async function selectRadixOption(page: Page, trigger: Locator, value: string): Promise<void> {
  await expect(trigger).toBeVisible();
  await trigger.click();

  const listbox = page.locator('[data-open] [role="listbox"]:not([hidden])').last();
  await expect(listbox).toBeVisible();

  const option = listbox.locator(`[role="option"][data-option-value="${escapeCssAttrValue(value)}"]`).first();
  await expect(option).toBeVisible();
  await option.click();
  await expect(trigger).toHaveAttribute('aria-expanded', 'false');
}

/**
 * Selects an option by visible label/regex on a custom Waygate `@base-ui/react` `Select` trigger.
 */
export async function selectRadixOptionByLabel(
  page: Page,
  trigger: Locator,
  label: string | RegExp,
): Promise<void> {
  await expect(trigger).toBeVisible();
  await trigger.click();

  const listbox = page.locator('[data-open] [role="listbox"]:not([hidden])').last();
  await expect(listbox).toBeVisible();

  const option = listbox.getByRole('option', { name: label }).first();
  await expect(option).toBeVisible();
  await option.click();
  await expect(trigger).toHaveAttribute('aria-expanded', 'false');
}

/**
 * Asserts the controlled value of a custom Waygate `@base-ui/react` `Select` trigger via `data-value`.
 */
export async function expectRadixSelectValue(trigger: Locator, expectedValue: string): Promise<void> {
  await expect(trigger).toHaveAttribute('data-value', expectedValue);
}

/**
 * Reads the current underlying value (`data-value`) of a custom Waygate `@base-ui/react` `Select` trigger.
 */
export async function getRadixSelectValue(trigger: Locator): Promise<string> {
  return (await trigger.getAttribute('data-value')) ?? '';
}

/**
 * Opens a Waygate `Select`, resolves the `data-option-value` of an option matching `text`,
 * and closes the popup cleanly with Escape.
 */
export async function findRadixOptionValueByText(
  page: Page,
  trigger: Locator,
  text: string | RegExp,
): Promise<string | null> {
  await expect(trigger).toBeVisible();
  await trigger.click();

  const listbox = page.locator('[data-open] [role="listbox"]:not([hidden])').last();
  await expect(listbox).toBeVisible();

  try {
    const option = listbox.locator('[role="option"]', { hasText: text }).first();
    await expect(option).toBeVisible();
    return await option.getAttribute('data-option-value');
  } finally {
    await page.keyboard.press('Escape');
    await expect(trigger).toHaveAttribute('aria-expanded', 'false');
  }
}

/**
 * Opens a Waygate `Select`, asserts an option's disabled state and optional visible text,
 * and closes the popup cleanly with Escape.
 */
export async function expectRadixOptionState(
  page: Page,
  trigger: Locator,
  value: string,
  assertions: { disabled?: boolean; text?: string | RegExp },
): Promise<void> {
  await expect(trigger).toBeVisible();
  await trigger.click();

  const listbox = page.locator('[data-open] [role="listbox"]:not([hidden])').last();
  await expect(listbox).toBeVisible();

  try {
    const option = listbox
      .locator(`[role="option"][data-option-value="${escapeCssAttrValue(value)}"]`)
      .first();
    await expect(option).toBeVisible();
    if (assertions.disabled === true) {
      await expect(option).toHaveAttribute('data-disabled', '');
    } else if (assertions.disabled === false) {
      await expect(option).not.toHaveAttribute('data-disabled', '');
    }
    if (assertions.text !== undefined) {
      await expect(option).toContainText(assertions.text);
    }
  } finally {
    await page.keyboard.press('Escape');
    await expect(trigger).toHaveAttribute('aria-expanded', 'false');
  }
}
