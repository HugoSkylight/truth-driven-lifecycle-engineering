class ProtocolAdapter:
    def forward(self, amount: int) -> dict:
        return {"amount": amount}
