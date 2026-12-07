package command

// Transferable は別のサーバーへ移せるプレイヤー(ClientboundTransferPacket)。
type Transferable interface{ Transfer(host string, port int) }

// /transfer(TransferCommand を javap で確認)。人数が 0 なら commands.transfer.error.no_players。
func init() {
	transfer := func(c *Ctx, host string, port int, ps []Player) (int, error) {
		n := 0
		var last Player
		for _, p := range ps {
			if t, ok := p.(Transferable); ok {
				t.Transfer(host, port)
			}
			last = p
			n++
		}
		switch n {
		case 0:
			return 0, fail("commands.transfer.error.no_players")
		case 1:
			c.Src.SendSuccess(translate("commands.transfer.success.single", last.DisplayName(), host, int32(port)), true)
		default:
			c.Src.SendSuccess(translate("commands.transfer.success.multiple", int32(n), host, int32(port)), true)
		}
		return n, nil
	}
	register("transfer <hostname>", func(c *Ctx) (int, error) {
		p, err := c.SelfPlayer()
		if err != nil {
			return 0, err
		}
		return transfer(c, c.Str("hostname"), 25565, []Player{p})
	})
	register("transfer <hostname> <port>", func(c *Ctx) (int, error) {
		p, err := c.SelfPlayer()
		if err != nil {
			return 0, err
		}
		return transfer(c, c.Str("hostname"), c.Int("port"), []Player{p})
	})
	register("transfer <hostname> <port> <players>", func(c *Ctx) (int, error) {
		ps, err := c.Players("players")
		if err != nil {
			return 0, err
		}
		return transfer(c, c.Str("hostname"), c.Int("port"), ps)
	})
}
