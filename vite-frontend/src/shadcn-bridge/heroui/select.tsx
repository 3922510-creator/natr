import * as React from "react";
import { ChevronDownIcon } from "lucide-react";

import { FieldContainer, extractText, type FieldMetaProps } from "./shared";

import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useI18n } from "@/i18n";
import { cn } from "@/lib/utils";

export interface SelectProps<T = unknown> extends FieldMetaProps {
  "aria-label"?: string;
  children?: React.ReactNode | ((item: T) => React.ReactNode);
  className?: string;
  classNames?: { base?: string; trigger?: string; [key: string]: string | undefined };
  disabledKeys?: Iterable<React.Key>;
  isDisabled?: boolean;
  items?: Iterable<T>;
  onSelectionChange?: (keys: Set<React.Key>) => void;
  placeholder?: string;
  selectedKeys?: Iterable<React.Key>;
  selectionMode?: "single" | "multiple";
  size?: "sm" | "md" | "lg";
  variant?: string;
  dropdownPlacement?: "bottom" | "top";
}

export interface SelectItemProps {
  children?: React.ReactNode;
  description?: React.ReactNode;
  textValue?: string;
}

export function SelectItem(_props: SelectItemProps) {
  return null;
}

SelectItem.displayName = "HeroSelectItem";

function readOptions(children: React.ReactNode) {
  const options: { key: string; label: string; content: React.ReactNode; description: React.ReactNode }[] = [];
  function collect(nodes: React.ReactNode) {
    React.Children.forEach(nodes, (child) => {
      if (!React.isValidElement<SelectItemProps>(child)) return;
      if (child.type === React.Fragment) {
        collect(child.props.children);
      } else if (child.type === SelectItem) {
        const key = child.key ?? String(options.length);
        const { children: content, description, textValue } = child.props;

        options.push({ key, label: textValue ?? (extractText(content) || key), content, description });
      }
    });
  }
  collect(children);

  return options;
}

export function Select<T>({
  "aria-label": ariaLabel,
  children,
  className,
  classNames,
  description,
  disabledKeys,
  errorMessage,
  isDisabled,
  isInvalid,
  isRequired,
  items,
  label,
  onSelectionChange,
  placeholder,
  selectedKeys,
  selectionMode = "single",
  size,
  dropdownPlacement = "bottom",
}: SelectProps<T>) {
  const { t } = useI18n();
  const id = React.useId();
  const options = readOptions(typeof children === "function" ? Array.from(items ?? [], children) : children);
  const disabled = new Set(Array.from(disabledKeys ?? [], String));
  const selected = new Set(Array.from(selectedKeys ?? [], String));
  const allSelected = Array.from(selected);
  const selectedText = allSelected.map((key) => options.find((option) => option.key === key)?.label ?? key).join("、");
  const multiple = selectionMode === "multiple";
  const optionClass = "min-h-11 cursor-pointer touch-manipulation text-sm sm:min-h-8";
  const optionContent = (option: (typeof options)[number]) => (
    <div className="min-w-0 flex-1 break-words">
      {option.content ?? option.label}
      {option.description && <div className="text-xs text-default-500">{option.description}</div>}
    </div>
  );

  return (
    <FieldContainer
      className={classNames?.base}
      description={description}
      errorMessage={errorMessage}
      id={id}
      isInvalid={isInvalid}
      isRequired={isRequired}
      label={label}
    >
      <DropdownMenu>
        <DropdownMenuTrigger asChild disabled={isDisabled}>
          <button
            aria-describedby={isInvalid && errorMessage ? `${id}-error` : undefined}
            aria-label={label ? undefined : ariaLabel}
            className={cn(
              "group flex w-full min-w-0 touch-manipulation items-center gap-2 rounded-lg border border-input bg-background px-3 text-left text-foreground transition-[border-color,box-shadow] focus:outline-none focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/25 disabled:cursor-not-allowed disabled:opacity-60",
              size === "sm" ? "min-h-8 text-xs" : size === "lg" ? "min-h-10 text-base" : "min-h-9 text-sm",
              isInvalid && "border-danger focus-visible:border-danger focus-visible:ring-danger/20",
              classNames?.trigger,
              className,
            )}
            id={id}
            title={selectedText || undefined}
            type="button"
          >
            <span className={cn("min-w-0 flex-1 truncate", !allSelected.length && "text-default-500")}>
              {allSelected.length ? selectedText : placeholder ?? t("请选择")}
            </span>
            <ChevronDownIcon aria-hidden className="size-4 shrink-0 text-default-500 transition-transform group-data-[state=open]:rotate-180" />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align="start"
          className="z-[100] max-h-[min(16rem,var(--radix-dropdown-menu-content-available-height))] max-w-[var(--radix-dropdown-menu-content-available-width)] min-w-[min(8rem,var(--radix-dropdown-menu-trigger-width))] w-[var(--radix-dropdown-menu-trigger-width)] overscroll-contain"
          collisionPadding={8}
          side={dropdownPlacement}
        >
          {options.length === 0 ? (
            <div className="px-2 py-1 text-sm text-default-500">{t("暂无可选项")}</div>
          ) : multiple ? (
            options.map((option) => (
              <DropdownMenuCheckboxItem
                key={option.key}
                checked={selected.has(option.key)}
                className={optionClass}
                disabled={disabled.has(option.key)}
                textValue={option.label}
                onSelect={(event) => {
                  event.preventDefault();
                  const next = new Set<React.Key>(selected);

                  if (next.has(option.key)) next.delete(option.key);
                  else next.add(option.key);
                  onSelectionChange?.(next);
                }}
              >
                {optionContent(option)}
              </DropdownMenuCheckboxItem>
            ))
          ) : (
            <DropdownMenuRadioGroup
              value={allSelected[0]}
              onValueChange={(value) => onSelectionChange?.(new Set([value]))}
            >
              {options.map((option) => (
                <DropdownMenuRadioItem
                  key={option.key}
                  className={optionClass}
                  disabled={disabled.has(option.key)}
                  textValue={option.label}
                  value={option.key}
                >
                  {optionContent(option)}
                </DropdownMenuRadioItem>
              ))}
            </DropdownMenuRadioGroup>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
    </FieldContainer>
  );
}
