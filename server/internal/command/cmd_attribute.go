package command

// Attributable は属性をもつ生き物(プレイヤー)。
type Attributable interface {
	HasAttribute(name string) bool
	AttrValue(name string) float64
	AttrBase(name string) float64
	AttrHasModifier(name, id string) bool
	AttrModifierValue(name, id string) float64
	SetAttrBase(name string, v float64)
	ResetAttrBase(name string)
	AddAttrModifier(name, id string, amount float64, op int)
	RemoveAttrModifier(name, id string) bool
}

// attributeDescription は AttributeCommand.getAttributeDescription(属性の翻訳名)。
func attributeDescription(id string) Msg {
	ns, name, _ := cutNS(id)
	return translate("attribute.name." + ns + "." + name)
}

// /attribute(AttributeCommand を javap で確認)。
func init() {
	living := func(e Entity) (Attributable, error) {
		a, ok := e.(Attributable)
		if !ok {
			return nil, fail("commands.attribute.failed.entity", e.DisplayName())
		}
		return a, nil
	}
	// 引数を読み、属性をもつ実体を返す(getEntityWithAttribute)
	withAttr := func(c *Ctx) (Entity, Attributable, string, error) {
		e, err := c.Entity("target")
		if err != nil {
			return nil, nil, "", err
		}
		a, err := living(e)
		if err != nil {
			return nil, nil, "", err
		}
		id := c.Arg("attribute").(*ResourceArg).ID
		if !a.HasAttribute(id) {
			return nil, nil, "", fail("commands.attribute.failed.no_attribute", e.DisplayName(), attributeDescription(id))
		}
		return e, a, id, nil
	}
	scaled := func(v float64, c *Ctx) int {
		s := 1.0
		if _, ok := c.args["scale"]; ok {
			s = c.Double("scale")
		}
		return javaD2I(v * s)
	}
	idMsg := func(id string) Msg { return text(id) }

	get := func(c *Ctx) (int, error) {
		e, a, id, err := withAttr(c)
		if err != nil {
			return 0, err
		}
		v := a.AttrValue(id)
		c.Src.SendSuccess(translate("commands.attribute.value.get.success", attributeDescription(id), e.DisplayName(), v), false)
		return scaled(v, c), nil
	}
	register("attribute <target> <attribute> get", get)
	register("attribute <target> <attribute> get <scale>", get)

	baseGet := func(c *Ctx) (int, error) {
		e, a, id, err := withAttr(c)
		if err != nil {
			return 0, err
		}
		v := a.AttrBase(id)
		c.Src.SendSuccess(translate("commands.attribute.base_value.get.success", attributeDescription(id), e.DisplayName(), v), false)
		return scaled(v, c), nil
	}
	register("attribute <target> <attribute> base get", baseGet)
	register("attribute <target> <attribute> base get <scale>", baseGet)

	register("attribute <target> <attribute> base set <value>", func(c *Ctx) (int, error) {
		e, err := c.Entity("target")
		if err != nil {
			return 0, err
		}
		a, id, err := instance(c, e, living)
		if err != nil {
			return 0, err
		}
		v := c.Double("value")
		a.SetAttrBase(id, v)
		c.Src.SendSuccess(translate("commands.attribute.base_value.set.success", attributeDescription(id), e.DisplayName(), v), false)
		return 1, nil
	})
	register("attribute <target> <attribute> base reset", func(c *Ctx) (int, error) {
		e, err := c.Entity("target")
		if err != nil {
			return 0, err
		}
		a, err := living(e)
		if err != nil {
			return 0, err
		}
		id := c.Arg("attribute").(*ResourceArg).ID
		if !a.HasAttribute(id) {
			return 0, fail("commands.attribute.failed.no_attribute", e.DisplayName(), attributeDescription(id))
		}
		a.ResetAttrBase(id)
		c.Src.SendSuccess(translate("commands.attribute.base_value.reset.success", attributeDescription(id), e.DisplayName(), a.AttrBase(id)), false)
		return 1, nil
	})

	for op, name := range []string{"add_value", "add_multiplied_base", "add_multiplied_total"} {
		op := op
		register("attribute <target> <attribute> modifier add <id> <value> "+name, func(c *Ctx) (int, error) {
			e, err := c.Entity("target")
			if err != nil {
				return 0, err
			}
			a, id, err := instance(c, e, living)
			if err != nil {
				return 0, err
			}
			mid := c.Str("id")
			if a.AttrHasModifier(id, mid) {
				return 0, fail("commands.attribute.failed.modifier_already_present", idMsg(mid), attributeDescription(id), e.DisplayName())
			}
			a.AddAttrModifier(id, mid, c.Double("value"), op)
			c.Src.SendSuccess(translate("commands.attribute.modifier.add.success", idMsg(mid), attributeDescription(id), e.DisplayName()), false)
			return 1, nil
		})
	}
	register("attribute <target> <attribute> modifier remove <id>", func(c *Ctx) (int, error) {
		e, err := c.Entity("target")
		if err != nil {
			return 0, err
		}
		a, id, err := instance(c, e, living)
		if err != nil {
			return 0, err
		}
		mid := c.Str("id")
		if !a.RemoveAttrModifier(id, mid) {
			return 0, fail("commands.attribute.failed.no_modifier", attributeDescription(id), e.DisplayName(), idMsg(mid))
		}
		c.Src.SendSuccess(translate("commands.attribute.modifier.remove.success", idMsg(mid), attributeDescription(id), e.DisplayName()), false)
		return 1, nil
	})
	modGet := func(c *Ctx) (int, error) {
		e, a, id, err := withAttr(c)
		if err != nil {
			return 0, err
		}
		mid := c.Str("id")
		if !a.AttrHasModifier(id, mid) {
			return 0, fail("commands.attribute.failed.no_modifier", attributeDescription(id), e.DisplayName(), idMsg(mid))
		}
		v := a.AttrModifierValue(id, mid)
		c.Src.SendSuccess(translate("commands.attribute.modifier.value.get.success", idMsg(mid), attributeDescription(id), e.DisplayName(), v), false)
		return scaled(v, c), nil
	}
	register("attribute <target> <attribute> modifier value get <id>", modGet)
	register("attribute <target> <attribute> modifier value get <id> <scale>", modGet)
}

// instance は getAttributeInstance(属性がなければ no_attribute)。
func instance(c *Ctx, e Entity, living func(Entity) (Attributable, error)) (Attributable, string, error) {
	a, err := living(e)
	if err != nil {
		return nil, "", err
	}
	id := c.Arg("attribute").(*ResourceArg).ID
	if !a.HasAttribute(id) {
		return nil, "", fail("commands.attribute.failed.no_attribute", e.DisplayName(), attributeDescription(id))
	}
	return a, id, nil
}

// javaD2I は Java の (int) double(NaN は 0、範囲外は端に丸める)。
func javaD2I(v float64) int {
	switch {
	case v != v:
		return 0
	case v >= 2147483647:
		return 2147483647
	case v <= -2147483648:
		return -2147483648
	}
	return int(v)
}
