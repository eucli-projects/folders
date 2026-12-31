// 零外部依赖原生 CDP 页面驱动适配器：为 verify-ui-light 的模块化场景提供
// 稳定、可组合的 locator / role / label / text / 鼠标 / 键盘 / 截图接口。
import path from 'node:path'
import {
  captureScreenshot,
  evaluate,
  KEY_MAP,
  pressKey as cdpPressKey,
  sleep,
} from '../../common/node-cdp/index.mjs'

const DEFAULT_TIMEOUT_MS = 15_000
const POLL_INTERVAL_MS = 100

const EXTRA_KEYS = {
  Space: {
    key: ' ',
    code: 'Space',
    text: ' ',
    unmodifiedText: ' ',
    windowsVirtualKeyCode: 32,
  },
}

export function serializeMatcher(matcher, exact = false) {
  if (matcher === undefined || matcher === null) return null
  if (matcher instanceof RegExp) {
    return { kind: 'regex', source: matcher.source, flags: matcher.flags }
  }
  return { kind: 'string', value: String(matcher), exact: Boolean(exact) }
}

export function createLocatorSteps(steps = []) {
  return Object.freeze([...steps])
}

// 注入到页面执行的纯函数：按链式定位步骤求值并返回匹配元素数组。
export const RESOLVE_LOCATOR_SOURCE = `(function resolveLocator(steps) {
  const norm = (s) => String(s || '').replace(/\\s+/g, ' ').trim();
  const matchText = (candidate, matcher) => {
    if (!matcher) return true;
    const text = norm(candidate);
    if (matcher.kind === 'regex') {
      return new RegExp(matcher.source, matcher.flags).test(text);
    }
    const target = norm(matcher.value);
    return matcher.exact ? text === target : text.includes(target);
  };
  const isVisible = (el) => {
    if (!el || !el.isConnected) return false;
    const style = getComputedStyle(el);
    if (style.display === 'none' || style.visibility === 'hidden') return false;
    const rects = el.getClientRects();
    if (rects.length > 0) {
      for (const r of rects) {
        if (r.width > 0 || r.height > 0) return true;
      }
    }
    if (el.tagName === 'INPUT' && el.type === 'checkbox') {
      const label = el.closest('label');
      if (label && label.getClientRects().length > 0) return true;
    }
    return false;
  };
  const labelledByText = (el) => {
    const ids = (el.getAttribute('aria-labelledby') || '').trim().split(/\\s+/).filter(Boolean);
    if (!ids.length) return '';
    return ids.map((id) => norm(document.getElementById(id)?.textContent || '')).filter(Boolean).join(' ');
  };
  const controlLabelTexts = (el) => {
    const texts = [];
    const aria = el.getAttribute('aria-label');
    if (aria) texts.push(aria);
    const lbt = labelledByText(el);
    if (lbt) texts.push(lbt);
    if (el.labels && el.labels.length) {
      for (const label of Array.from(el.labels)) {
        const clone = label.cloneNode(true);
        clone.querySelectorAll('input, textarea, select').forEach((n) => n.remove());
        const txt = norm(clone.textContent || '');
        if (txt) texts.push(txt);
        const raw = norm(label.textContent || '');
        if (raw && raw !== txt) texts.push(raw);
      }
    }
    const id = el.getAttribute('id');
    if (id) {
      for (const label of document.querySelectorAll('label[for]')) {
        if (label.getAttribute('for') === id) {
          texts.push(norm(label.textContent || ''));
        }
      }
    }
    return texts;
  };
  const accessibleName = (el) => {
    const aria = el.getAttribute('aria-label');
    if (aria) return norm(aria);
    const lbt = labelledByText(el);
    if (lbt) return lbt;
    const tag = el.tagName;
    if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') {
      const labels = controlLabelTexts(el);
      if (labels.length) return norm(labels[0]);
      if (el.getAttribute('placeholder')) return norm(el.getAttribute('placeholder'));
      if (tag === 'INPUT' && ['button', 'submit', 'reset'].includes(el.type)) return norm(el.value);
    }
    return norm(el.textContent || '');
  };
  const roleSelector = (role) => {
    switch (role) {
      case 'button': return 'button, [role="button"], input[type="button"], input[type="submit"], input[type="reset"]';
      case 'dialog': return '[role="dialog"], dialog';
      case 'combobox': return '[role="combobox"], select';
      case 'option': return '[role="option"], option';
      case 'menuitem': return '[role="menuitem"]';
      case 'progressbar': return '[role="progressbar"], progress';
      case 'checkbox': return 'input[type="checkbox"], [role="checkbox"]';
      case 'switch': return 'input[type="checkbox"][role="switch"], [role="switch"]';
      case 'tab': return '[role="tab"]';
      case 'listbox': return '[role="listbox"]';
      case 'menu': return '[role="menu"]';
      default: return '[role="' + role + '"]';
    }
  };
  const dedupe = (list) => {
    const seen = new Set();
    const out = [];
    for (const el of list) {
      if (el && !seen.has(el)) {
        seen.add(el);
        out.push(el);
      }
    }
    return out;
  };
  const queryAllFromRoots = (roots, selector) => {
    const out = [];
    for (const root of roots) {
      if (!root || typeof root.querySelectorAll !== 'function') continue;
      for (const el of root.querySelectorAll(selector)) out.push(el);
    }
    return dedupe(out);
  };

  let nodes = [document];
  for (const step of steps) {
    if (step.type === 'css') {
      nodes = queryAllFromRoots(nodes, step.selector);
      if (step.hasText) {
        nodes = nodes.filter((el) => matchText(el.textContent || '', step.hasText));
      }
    } else if (step.type === 'role') {
      const candidates = queryAllFromRoots(nodes, roleSelector(step.role));
      nodes = step.name
        ? candidates.filter((el) => matchText(accessibleName(el), step.name))
        : candidates;
    } else if (step.type === 'label') {
      const controls = queryAllFromRoots(
        nodes,
        'input, textarea, select, [role="checkbox"], [role="switch"], [role="combobox"], [aria-label]',
      );
      const matched = [];
      for (const el of controls) {
        const texts = controlLabelTexts(el);
        if (texts.some((t) => matchText(t, step.label))) matched.push(el);
      }
      nodes = dedupe(matched);
    } else if (step.type === 'text') {
      const all = queryAllFromRoots(nodes, '*');
      const matching = all.filter((el) => {
        if (!isVisible(el)) return false;
        const tag = el.tagName;
        if (tag === 'SCRIPT' || tag === 'STYLE' || tag === 'HEAD' || tag === 'HTML' || tag === 'BODY') return false;
        return matchText(el.textContent || '', step.text);
      });
      // 取最内层命中节点，避免父容器重复命中。
      nodes = matching.filter((el) => !matching.some((other) => other !== el && el.contains(other)));
    } else if (step.type === 'filter') {
      if (step.hasText) {
        nodes = nodes.filter((el) => matchText(el.textContent || '', step.hasText));
      }
    } else if (step.type === 'first') {
      nodes = nodes.length ? [nodes[0]] : [];
    }
  }
  return { nodes, isVisible };
})`

async function dispatchKey(connection, keyName) {
  const extra = EXTRA_KEYS[keyName]
  if (extra) {
    await connection.send('Input.dispatchKeyEvent', {
      type: 'keyDown',
      key: extra.key,
      code: extra.code,
      text: extra.text,
      unmodifiedText: extra.unmodifiedText,
      windowsVirtualKeyCode: extra.windowsVirtualKeyCode,
      nativeVirtualKeyCode: extra.windowsVirtualKeyCode,
    })
    await connection.send('Input.dispatchKeyEvent', {
      type: 'keyUp',
      key: extra.key,
      code: extra.code,
      windowsVirtualKeyCode: extra.windowsVirtualKeyCode,
      nativeVirtualKeyCode: extra.windowsVirtualKeyCode,
    })
    return
  }
  if (KEY_MAP[keyName]) {
    await cdpPressKey(connection, keyName)
    return
  }
  await cdpPressKey(connection, keyName)
}

async function dispatchMouseClick(connection, x, y, button = 'left') {
  const cdpButton = button === 'right' ? 'right' : 'left'
  const buttons = cdpButton === 'right' ? 2 : 1
  await connection.send('Input.dispatchMouseEvent', {
    type: 'mouseMoved',
    x,
    y,
    button: 'none',
    buttons: 0,
  })
  await connection.send('Input.dispatchMouseEvent', {
    type: 'mousePressed',
    x,
    y,
    button: cdpButton,
    buttons,
    clickCount: 1,
  })
  await connection.send('Input.dispatchMouseEvent', {
    type: 'mouseReleased',
    x,
    y,
    button: cdpButton,
    buttons: 0,
    clickCount: 1,
  })
}

export function createCdpPage(connection, { evidenceDir, defaultTimeoutMs = DEFAULT_TIMEOUT_MS } = {}) {
  let timeoutBudgetMs = defaultTimeoutMs

  async function evalWithLocator(steps, bodySource, extraArg = null) {
    const expr = `(async (steps, extra) => {
      const resolved = (${RESOLVE_LOCATOR_SOURCE})(steps);
      const { nodes, isVisible } = resolved;
      ${bodySource}
    })(${JSON.stringify(steps)}, ${JSON.stringify(extraArg)})`
    return evaluate(connection, expr)
  }

  async function waitForLocator(steps, { state = 'visible', timeout = timeoutBudgetMs } = {}) {
    const deadline = Date.now() + timeout
    while (Date.now() < deadline) {
      const snap = await evalWithLocator(
        steps,
        `return { count: nodes.length, visibleCount: nodes.filter(isVisible).length };`,
      )
      if (state === 'visible' && snap.visibleCount > 0) return snap
      if (state === 'hidden' && snap.visibleCount === 0) return snap
      if (state === 'detached' && snap.count === 0) return snap
      await sleep(POLL_INTERVAL_MS)
    }
    throw new Error(`等待定位器状态 ${state} 超时（${timeout}ms）：${JSON.stringify(steps)}`)
  }

  function makeLocator(steps) {
    const loc = {
      steps,
      locator(selector, options = {}) {
        return makeLocator([
          ...steps,
          {
            type: 'css',
            selector,
            hasText: options.hasText !== undefined ? serializeMatcher(options.hasText, false) : null,
          },
        ])
      },
      getByRole(role, options = {}) {
        return makeLocator([
          ...steps,
          {
            type: 'role',
            role,
            name: options.name !== undefined ? serializeMatcher(options.name, options.exact) : null,
          },
        ])
      },
      getByLabel(label, options = {}) {
        return makeLocator([
          ...steps,
          {
            type: 'label',
            label: serializeMatcher(label, options.exact),
          },
        ])
      },
      getByText(text, options = {}) {
        return makeLocator([
          ...steps,
          {
            type: 'text',
            text: serializeMatcher(text, options.exact),
          },
        ])
      },
      filter(options = {}) {
        return makeLocator([
          ...steps,
          {
            type: 'filter',
            hasText: options.hasText !== undefined ? serializeMatcher(options.hasText, false) : null,
          },
        ])
      },
      first() {
        return makeLocator([...steps, { type: 'first' }])
      },
      async waitFor(options = {}) {
        await waitForLocator(steps, options)
      },
      async count() {
        return Number(await evalWithLocator(steps, `return nodes.length;`))
      },
      async click(options = {}) {
        const timeout = options.timeout ?? timeoutBudgetMs
        const button = options.button ?? 'left'
        const position = options.position ?? null
        const deadline = Date.now() + timeout
        let lastReason = '元素未出现'
        while (Date.now() < deadline) {
          const probe = await evalWithLocator(
            steps,
            `
              const el = nodes.find(isVisible) || null;
              if (!el) return { ok: false, reason: '元素不可见' };
              if (el.disabled || el.getAttribute('aria-disabled') === 'true') {
                return { ok: false, reason: '元素处于禁用状态' };
              }
              if (!extra.position) {
                const r0 = el.getBoundingClientRect();
                const outOfView = r0.bottom <= 0 || r0.top >= window.innerHeight || r0.right <= 0 || r0.left >= window.innerWidth;
                if (outOfView && typeof el.scrollIntoView === 'function') {
                  el.scrollIntoView({ block: 'center', inline: 'center', behavior: 'instant' });
                }
              }
              const rect1 = el.getBoundingClientRect();
              if (rect1.width <= 0 || rect1.height <= 0) {
                return { ok: false, reason: '元素尺寸为空' };
              }
              const isHiddenCheckbox = el.tagName === 'INPUT' && el.type === 'checkbox';
              for (let cur = isHiddenCheckbox ? el.parentElement : el; cur && cur !== document.documentElement; cur = cur.parentElement) {
                const opacity = parseFloat(getComputedStyle(cur).opacity);
                if (!Number.isNaN(opacity) && opacity < 0.98) {
                  return { ok: false, reason: '元素仍在淡入动画中（opacity=' + opacity.toFixed(2) + '）' };
                }
              }
              await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
              if (!el.isConnected || !isVisible(el)) {
                return { ok: false, reason: '元素在稳定帧后不可见' };
              }
              const rect = el.getBoundingClientRect();
              const stable =
                Math.abs(rect.left - rect1.left) <= 0.5 &&
                Math.abs(rect.top - rect1.top) <= 0.5 &&
                Math.abs(rect.width - rect1.width) <= 0.5 &&
                Math.abs(rect.height - rect1.height) <= 0.5;
              if (!stable) {
                return { ok: false, reason: '元素位置或尺寸仍在动画变化中' };
              }
              const x = extra.position ? rect.left + extra.position.x : rect.left + rect.width / 2;
              const y = extra.position ? rect.top + extra.position.y : rect.top + rect.height / 2;
              const hit = document.elementFromPoint(x, y);
              const label = el.closest('label');
              const btnRoot = el.closest('.MuiButtonBase-root');
              const unoccluded = Boolean(
                hit && (
                  hit === el ||
                  el.contains(hit) ||
                  (label && label.contains(hit)) ||
                  (btnRoot && btnRoot.contains(hit))
                )
              );
              if (!unoccluded) {
                if (!extra.position && typeof el.scrollIntoView === 'function') {
                  el.scrollIntoView({ block: 'center', inline: 'center', behavior: 'instant' });
                }
                const hitDesc = hit ? (hit.tagName + (hit.className ? '.' + String(hit.className).trim().split(/\\s+/).slice(0, 2).join('.') : '')) : 'null';
                return { ok: false, reason: '点击目标被遮挡（hit=' + hitDesc + '）' };
              }
              return { ok: true, x: Math.round(x * 10) / 10, y: Math.round(y * 10) / 10 };
            `,
            { position },
          )
          if (probe?.ok) {
            await dispatchMouseClick(connection, probe.x, probe.y, button)
            return
          }
          lastReason = probe?.reason || lastReason
          await sleep(50)
        }
        throw new Error(`点击定位器超时（${timeout}ms，${lastReason}）：${JSON.stringify(steps)}`)
      },
      async fill(value, options = {}) {
        const timeout = options.timeout ?? timeoutBudgetMs
        const text = String(value)
        const deadline = Date.now() + timeout
        let lastReason = '输入框不可见'
        while (Date.now() < deadline) {
          const probe = await evalWithLocator(
            steps,
            `
              const el = nodes.find(isVisible) || null;
              if (!el) return { ok: false, reason: '输入框不可见' };
              if (el.disabled || el.readOnly || el.getAttribute('aria-disabled') === 'true') {
                return { ok: false, reason: '输入框处于禁用或只读状态' };
              }
              const r1 = el.getBoundingClientRect();
              if (r1.width <= 0 || r1.height <= 0) return { ok: false, reason: '输入框尺寸为空' };
              for (let cur = el; cur && cur !== document.documentElement; cur = cur.parentElement) {
                const opacity = parseFloat(getComputedStyle(cur).opacity);
                if (!Number.isNaN(opacity) && opacity < 0.98) {
                  return { ok: false, reason: '输入框仍在淡入动画中（opacity=' + opacity.toFixed(2) + '）' };
                }
              }
              await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
              if (!el.isConnected || !isVisible(el)) return { ok: false, reason: '输入框在稳定帧后不可见' };
              const r2 = el.getBoundingClientRect();
              const stable =
                Math.abs(r2.left - r1.left) <= 0.5 &&
                Math.abs(r2.top - r1.top) <= 0.5 &&
                Math.abs(r2.width - r1.width) <= 0.5 &&
                Math.abs(r2.height - r1.height) <= 0.5;
              if (!stable) return { ok: false, reason: '输入框位置或尺寸仍在动画变化中' };
              if (typeof el.scrollIntoView === 'function') {
                const outOfView = r2.bottom <= 0 || r2.top >= window.innerHeight || r2.right <= 0 || r2.left >= window.innerWidth;
                if (outOfView) el.scrollIntoView({ block: 'center', inline: 'center', behavior: 'instant' });
              }
              if (typeof el.focus === 'function') el.focus();
              try {
                if (typeof el.select === 'function') el.select();
              } catch {
                // 部分 input type 不支持 select()，交由下方 Ctrl+A 处理。
              }
              return { ok: true, focused: document.activeElement === el };
            `,
          )
          if (!probe?.ok) {
            lastReason = probe?.reason || lastReason
            await sleep(50)
            continue
          }
          // 通过原生 CDP 键盘全选 + 退格 + Input.insertText 写入，确保 React 受控组件同步感知变更。
          await connection.send('Input.dispatchKeyEvent', {
            type: 'rawKeyDown',
            modifiers: 2,
            key: 'a',
            code: 'KeyA',
            windowsVirtualKeyCode: 65,
            nativeVirtualKeyCode: 65,
          })
          await connection.send('Input.dispatchKeyEvent', {
            type: 'keyUp',
            modifiers: 2,
            key: 'a',
            code: 'KeyA',
            windowsVirtualKeyCode: 65,
            nativeVirtualKeyCode: 65,
          })
          await dispatchKey(connection, 'Backspace')
          if (text.length > 0) {
            await connection.send('Input.insertText', { text })
          }
          const verified = await evalWithLocator(
            steps,
            `
              await new Promise((resolve) => requestAnimationFrame(resolve));
              const el = nodes.find(isVisible) || nodes[0];
              if (!el) return { matched: false, actual: null };
              return { matched: el.value === extra.value, actual: el.value };
            `,
            { value: text },
          )
          if (verified?.matched) return
          lastReason = `写入后值未匹配（want=${JSON.stringify(text)} got=${JSON.stringify(verified?.actual)}）`
          await sleep(50)
        }
        throw new Error(`填充定位器超时（${timeout}ms，${lastReason}）：${JSON.stringify(steps)}`)
      },
      async check(options = {}) {
        const timeout = options.timeout ?? timeoutBudgetMs
        const deadline = Date.now() + timeout
        while (Date.now() < deadline) {
          const ready = await evalWithLocator(
            steps,
            `
              const el = nodes.find(isVisible) || null;
              if (!el || el.disabled || el.getAttribute('aria-disabled') === 'true') return { ready: false };
              const checked = Boolean(el.checked || el.getAttribute('aria-checked') === 'true');
              if (!checked) el.click();
              return { ready: true, checked };
            `,
          )
          if (ready?.ready) {
            if (ready.checked || (await loc.isChecked())) return
          }
          await sleep(50)
        }
        throw new Error(`勾选未生效：${JSON.stringify(steps)}`)
      },
      async uncheck(options = {}) {
        const timeout = options.timeout ?? timeoutBudgetMs
        const deadline = Date.now() + timeout
        while (Date.now() < deadline) {
          const ready = await evalWithLocator(
            steps,
            `
              const el = nodes.find(isVisible) || null;
              if (!el || el.disabled || el.getAttribute('aria-disabled') === 'true') return { ready: false };
              const checked = Boolean(el.checked || el.getAttribute('aria-checked') === 'true');
              if (checked) el.click();
              return { ready: true, checked };
            `,
          )
          if (ready?.ready) {
            if (!ready.checked || !(await loc.isChecked())) return
          }
          await sleep(50)
        }
        throw new Error(`取消勾选未生效：${JSON.stringify(steps)}`)
      },
      async focus(options = {}) {
        const timeout = options.timeout ?? timeoutBudgetMs
        await waitForLocator(steps, { state: 'visible', timeout })
        await evalWithLocator(
          steps,
          `
            const el = nodes.find(isVisible) || nodes[0];
            if (!el || typeof el.focus !== 'function') throw new Error('元素不可聚焦');
            el.focus();
            return true;
          `,
        )
      },
      async isChecked(options = {}) {
        const timeout = options.timeout ?? timeoutBudgetMs
        await waitForLocator(steps, { state: 'visible', timeout })
        return Boolean(
          await evalWithLocator(
            steps,
            `
              const el = nodes.find(isVisible) || nodes[0];
              if (!el) return false;
              return Boolean(el.checked || el.getAttribute('aria-checked') === 'true');
            `,
          ),
        )
      },
      async isEnabled(options = {}) {
        const timeout = options.timeout ?? timeoutBudgetMs
        await waitForLocator(steps, { state: 'visible', timeout })
        return Boolean(
          await evalWithLocator(
            steps,
            `
              const el = nodes.find(isVisible) || nodes[0];
              if (!el) return false;
              return !el.disabled && el.getAttribute('aria-disabled') !== 'true';
            `,
          ),
        )
      },
      async getAttribute(name, options = {}) {
        const timeout = options.timeout ?? timeoutBudgetMs
        await waitForLocator(steps, { state: 'visible', timeout })
        return evalWithLocator(
          steps,
          `
            const el = nodes.find(isVisible) || nodes[0];
            return el ? el.getAttribute(extra.name) : null;
          `,
          { name },
        )
      },
      async evaluate(fn, arg) {
        await waitForLocator(steps, { state: 'visible', timeout: timeoutBudgetMs })
        const expr = `((steps, arg) => {
          const resolved = (${RESOLVE_LOCATOR_SOURCE})(steps);
          const el = resolved.nodes.find(resolved.isVisible) || resolved.nodes[0];
          if (!el) throw new Error('locator.evaluate 未找到目标元素');
          return (${fn.toString()})(el, arg);
        })(${JSON.stringify(steps)}, ${arg === undefined ? 'undefined' : JSON.stringify(arg)})`
        return evaluate(connection, expr)
      },
    }
    return loc
  }

  return {
    setDefaultTimeout(ms) {
      timeoutBudgetMs = ms
    },
    locator(selector, options = {}) {
      return makeLocator([]).locator(selector, options)
    },
    getByRole(role, options = {}) {
      return makeLocator([]).getByRole(role, options)
    },
    getByLabel(label, options = {}) {
      return makeLocator([]).getByLabel(label, options)
    },
    getByText(text, options = {}) {
      return makeLocator([]).getByText(text, options)
    },
    async evaluate(fn, arg) {
      const serializedArg = arg === undefined ? '' : JSON.stringify(arg)
      return evaluate(connection, `(${fn.toString()})(${serializedArg})`)
    },
    async waitForFunction(fn, arg, options = {}) {
      const timeout = options.timeout ?? timeoutBudgetMs
      const deadline = Date.now() + timeout
      let lastError = null
      while (Date.now() < deadline) {
        try {
          const val = await this.evaluate(fn, arg)
          if (val) return val
        } catch (error) {
          const msg = String(error?.message || error)
          if (msg.includes('错误提示')) throw error
          lastError = error
        }
        await sleep(POLL_INTERVAL_MS)
      }
      throw new Error(
        `waitForFunction 超时（${timeout}ms）${lastError ? `：${lastError.message}` : ''}`,
      )
    },
    keyboard: {
      async press(keyName) {
        await dispatchKey(connection, keyName)
      },
    },
    mouse: {
      async move(x, y, { buttons = 0, modifiers = 0 } = {}) {
        await connection.send('Input.dispatchMouseEvent', {
          type: 'mouseMoved',
          x,
          y,
          button: buttons === 1 ? 'left' : 'none',
          buttons,
          modifiers,
        })
      },
      async down(x, y, { button = 'left', modifiers = 0 } = {}) {
        const cdpButton = button === 'right' ? 'right' : 'left'
        const buttons = cdpButton === 'right' ? 2 : 1
        await connection.send('Input.dispatchMouseEvent', {
          type: 'mousePressed',
          x,
          y,
          button: cdpButton,
          buttons,
          clickCount: 1,
          modifiers,
        })
      },
      async up(x, y, { button = 'left', modifiers = 0 } = {}) {
        const cdpButton = button === 'right' ? 'right' : 'left'
        await connection.send('Input.dispatchMouseEvent', {
          type: 'mouseReleased',
          x,
          y,
          button: cdpButton,
          buttons: 0,
          clickCount: 1,
          modifiers,
        })
      },
    },
    request: {
      async get(url) {
        const res = await fetch(url, { cache: 'no-store', signal: AbortSignal.timeout(timeoutBudgetMs) })
        return {
          ok: () => res.ok,
          status: () => res.status,
          text: () => res.text(),
        }
      },
    },
    async screenshot({ path: targetPath }) {
      const outPath = path.isAbsolute(targetPath)
        ? targetPath
        : path.join(evidenceDir || process.cwd(), targetPath)
      return captureScreenshot(connection, outPath)
    },
  }
}
