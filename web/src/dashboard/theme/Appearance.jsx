import { useState } from 'react';
import { Check, Monitor, Moon, Sun } from 'lucide-react';
import { THEMES } from './palettes';
import { themePreference, chooseTheme } from './preferences';

export default function Appearance() {
  const [choice, setChoice] = useState(themePreference);
  function update(next) {
    chooseTheme(next.mode, next.style);
    setChoice(next);
  }
  const mode = document.documentElement.dataset.theme;
  return (
    <>
      <div className="segments modes" role="group" aria-label="Color mode">
        {[
          [Sun, 'Light'],
          [Moon, 'Dark'],
          [Monitor, 'System'],
        ].map(([Icon, label]) => (
          <button
            key={label}
            aria-pressed={choice.mode === label.toLowerCase()}
            onClick={() => update({ ...choice, mode: label.toLowerCase() })}
          >
            <Icon />
            {label}
          </button>
        ))}
      </div>
      <div className="palettes" role="group" aria-label="Theme">
        {THEMES.map((theme) => {
          const selected = choice.style === theme.id;
          const palette = theme[mode];
          return (
            <button
              key={theme.id}
              aria-pressed={selected}
              onClick={() => update({ ...choice, style: theme.id })}
            >
              <span className="samples" style={{ background: palette.bg }}>
                {[palette.blue, palette.green, palette.purple].map(
                  (color, i) => (
                    <i key={i} style={{ background: color }} />
                  ),
                )}
              </span>
              {theme.label}
              {selected && <Check />}
            </button>
          );
        })}
      </div>
    </>
  );
}
