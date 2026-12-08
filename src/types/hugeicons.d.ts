declare module "@hugeicons/vue" {
  import type { App, DefineComponent } from "vue";

  export type IconSvgElement = readonly [
    string,
    Readonly<Record<string, string | number>>,
  ];
  export type IconSvgObject =
    | ([string, Record<string, string | number>])[]
    | readonly IconSvgElement[];

  export interface HugeiconsIconProps {
    icon: IconSvgObject;
    size?: number | string;
    strokeWidth?: number;
    absoluteStrokeWidth?: boolean;
    altIcon?: IconSvgObject;
    showAlt?: boolean;
    color?: string;
  }

  export const HugeiconsIcon: DefineComponent<HugeiconsIconProps>;

  export const HugeiconsPlugin: {
    install: (app: App) => void;
  };

  export default HugeiconsPlugin;
}
