import type { ComponentProps } from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { clsx } from "clsx";
import { twMerge } from "tailwind-merge";

// Tailored from the shadcn/ui Button for the two form actions used here.
const buttonVariants = cva("inline-flex shrink-0 items-center justify-center whitespace-nowrap", {
  variants: {
    variant: {
      default: "primary",
      outline: "border",
    },
  },
  defaultVariants: { variant: "default" },
});

export function Button({
  className, variant = "default", type = "button", ...props
}: ComponentProps<"button"> & VariantProps<typeof buttonVariants>) {
  return <button data-slot="button" type={type}
    className={twMerge(clsx(buttonVariants({ variant }), className))} {...props} />;
}
