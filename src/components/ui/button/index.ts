import type { VariantProps } from "class-variance-authority";
import { cva } from "class-variance-authority";

export { default as Button } from "./Button.vue";

export const buttonVariants = cva(
  "inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-[10px] text-[0.875rem] font-medium transition-[color,background-color,opacity,transform] duration-150 motion-safe:active:scale-[0.97] select-none shrink-0 disabled:opacity-45 disabled:pointer-events-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
  {
    variants: {
      variant: {
        default: "bg-primary text-primary-foreground hover:brightness-95 active:brightness-90",
        secondary: "bg-secondary text-secondary-foreground hover:brightness-95 active:brightness-90",
        outline: "border border-input bg-transparent text-foreground hover:bg-row-hover active:opacity-85",
        ghost: "bg-transparent text-foreground hover:bg-row-hover active:opacity-80",
        destructive: "bg-destructive-subtle text-destructive hover:brightness-95 active:brightness-90",
      },
      size: {
        default: "h-10 px-4",
        sm: "h-9 md:h-8 px-3 text-[0.8125rem]",
        icon: "h-11 w-11 md:h-9 md:w-9",
        "icon-sm": "h-11 w-11 md:h-8 md:w-8",
      },
    },
    defaultVariants: {
      variant: "default",
      size: "default",
    },
  },
);

export type ButtonVariants = VariantProps<typeof buttonVariants>;
